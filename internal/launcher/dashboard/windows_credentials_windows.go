//go:build windows

package dashboard

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/desktop"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

const maxCredentialResponseBytes = 1 << 20

// postCredential sends credential-bearing posts on Windows loopback over a
// freshly dialed connection whose server-side owner is verified against the
// instance's Job Object. Non-loopback requests stay on the existing client.
func (p *credentialPeer) postCredential(endpoint instanceEndpoint, path string, secret *string, body any, timeout time.Duration) (int, []byte, bool, error) {
	if !isLoopbackHost(endpoint.host) {
		return 0, nil, false, nil
	}
	if p == nil || p.manager == nil || p.instanceID == "" {
		return 0, nil, true, apperr.InstanceNotRunning()
	}
	status, content, err := postVerifiedLoopbackCredential(p.manager, p.instanceID, endpoint, path, secret, body, timeout)
	return status, content, true, err
}

func postVerifiedLoopbackCredential(manager *process.ProcessManager, instanceID string, endpoint instanceEndpoint, path string, secret *string, body any, timeout time.Duration) (int, []byte, error) {
	addr, ok := loopbackCredentialAddr(endpoint.host)
	if !ok {
		return 0, nil, apperr.InstanceNotRunning()
	}
	deadline := time.Now().Add(timeout)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	dialer := &net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), strconv.Itoa(int(endpoint.port))))
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return 0, nil, networkError("Dashboard stream failed")
		}
		return 0, nil, networkError("AstrBot dashboard is unreachable")
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, nil, networkError("AstrBot dashboard is unreachable")
	}
	clientAddr := conn.LocalAddr()
	serverAddr := conn.RemoteAddr()
	if !manager.OwnsDashboardConnection(instanceID, clientAddr, serverAddr) {
		return 0, nil, apperr.InstanceNotRunning()
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return 0, nil, networkError("Dashboard request failed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+serverAddr.String()+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, networkError("Dashboard request failed")
	}
	request.Host = serverAddr.String()
	request.Close = true
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", userAgent)
	if secret != nil {
		request.Header.Set(desktop.DesktopSessionHeader, *secret)
	}
	if err := request.Write(conn); err != nil {
		return 0, nil, networkError("Dashboard stream failed")
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil {
		return 0, nil, networkError("Dashboard stream failed")
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxCredentialResponseBytes+1))
	if err != nil || len(content) > maxCredentialResponseBytes {
		return 0, nil, networkError("Dashboard stream failed")
	}
	return response.StatusCode, content, nil
}
