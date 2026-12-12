//! One HTTP request over a verified Windows loopback connection.

use std::net::{IpAddr, SocketAddr};
use std::time::Duration;

use http_body_util::{BodyExt as _, Full, Limited};
use hyper::body::Bytes;
use hyper::client::conn::http1;
use hyper::header::{CONTENT_TYPE, HOST, USER_AGENT as USER_AGENT_HEADER};
use hyper::{Request, StatusCode};
use hyper_util::rt::TokioIo;
use serde_json::Value;
use tokio::net::TcpStream;

use super::{InstanceEndpoint, USER_AGENT};
use crate::error::{AppError, Result};
use crate::i18n::Locale;
use crate::network::desktop_session::DESKTOP_SESSION_HEADER;

pub(super) async fn post(
    endpoint: &InstanceEndpoint,
    path: &str,
    secret: Option<&str>,
    body: Value,
    timeout: Duration,
    locale: Locale,
) -> Result<(StatusCode, String)> {
    tokio::time::timeout(timeout, async {
        let ip = endpoint
            .host
            .trim_matches(['[', ']'])
            .parse::<IpAddr>()
            .ok()
            .filter(IpAddr::is_loopback)
            .ok_or_else(AppError::instance_not_running)?;
        let (manager, id) = endpoint
            .managed
            .as_ref()
            .ok_or_else(AppError::instance_not_running)?;
        let unreachable = |_| AppError::network(locale.dashboard_unreachable());
        let socket = TcpStream::connect(SocketAddr::new(ip, endpoint.port))
            .await
            .map_err(unreachable)?;
        let client = socket.local_addr().map_err(unreachable)?;
        let server = socket.peer_addr().map_err(unreachable)?;
        let manager = manager.clone();
        let id = id.clone();
        let verified = tokio::task::spawn_blocking(move || {
            manager.owns_dashboard_connection(&id, client, server)
        })
        .await
        .unwrap_or(false);
        if !verified {
            return Err(AppError::instance_not_running());
        }

        // Hyper sends on this socket only. No pool, redirect, or retry may
        // move the request (and its credentials) to a new connection.
        let stream_error = |_| AppError::network(locale.dashboard_stream_error());
        let (mut sender, connection) = http1::handshake(TokioIo::new(socket))
            .await
            .map_err(stream_error)?;
        let mut request = Request::post(path)
            .header(HOST, server.to_string())
            .header(USER_AGENT_HEADER, USER_AGENT)
            .header(CONTENT_TYPE, "application/json");
        if let Some(secret) = secret {
            request = request.header(DESKTOP_SESSION_HEADER, secret);
        }
        let request = request
            .body(Full::new(Bytes::from(body.to_string())))
            .map_err(|_| AppError::network(locale.dashboard_stream_error()))?;
        let exchange = async {
            let response = sender.send_request(request).await.map_err(stream_error)?;
            let status = response.status();
            let body = Limited::new(response.into_body(), 1024 * 1024)
                .collect()
                .await
                .map_err(|_| AppError::network(locale.dashboard_stream_error()))?
                .to_bytes();
            Ok((status, String::from_utf8_lossy(&body).into_owned()))
        };
        tokio::pin!(exchange);
        tokio::select! {
            result = &mut exchange => result,
            result = connection => {
                result.map_err(stream_error)?;
                exchange.await
            }
        }
    })
    .await
    .map_err(|_| AppError::network(locale.dashboard_stream_error()))?
}
