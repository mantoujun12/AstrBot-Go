package net

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"time"
)

// handshakeTimeout bounds a SOCKS handshake after the TCP connect.
const handshakeTimeout = connectTimeout

// dialSocks tunnels one connection through the SOCKS proxy. The target
// hostname is passed to the proxy un-resolved (SOCKS4a / SOCKS5 remote
// resolution), so local DNS settings cannot leak the destination.
func dialSocks(ctx context.Context, proxyURL *url.URL, targetAddr string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: connectTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", proxyDialAddr(proxyURL))
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(handshakeTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)

	switch proxyURL.Scheme {
	case "socks", "socks5", "socks5h":
		err = socks5Handshake(conn, targetAddr)
	default:
		err = socks4Handshake(conn, proxyURL.Scheme, targetAddr)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

// proxyDialAddr fills the port defaults reqwest applies: 1080 for SOCKS,
// 80/443 for the HTTP-family schemes.
func proxyDialAddr(proxyURL *url.URL) string {
	if proxyURL.Port() != "" {
		return proxyURL.Host
	}
	switch proxyURL.Scheme {
	case "socks", "socks4", "socks4a", "socks5", "socks5h":
		return net.JoinHostPort(proxyURL.Hostname(), "1080")
	case "https":
		return net.JoinHostPort(proxyURL.Hostname(), "443")
	default:
		return net.JoinHostPort(proxyURL.Hostname(), "80")
	}
}

// socks5Handshake performs the no-authentication SOCKS5 exchange.
func socks5Handshake(conn net.Conn, targetAddr string) error {
	// Greeting: one auth method, no authentication.
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return err
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return err
	}
	if reply[0] != 0x05 || reply[1] != 0x00 {
		return errors.New("socks5: the proxy requires an unsupported auth method")
	}

	host, portText, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return fmt.Errorf("socks5: invalid target %q", targetAddr)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return fmt.Errorf("socks5: invalid target port %q", portText)
	}

	request := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	request = append(request, host...)
	request = binary.BigEndian.AppendUint16(request, uint16(port))
	if _, err := conn.Write(request); err != nil {
		return err
	}

	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return err
	}
	if head[1] != 0x00 {
		return fmt.Errorf("socks5: the proxy refused the connection (code %d)", head[1])
	}
	// Consume the bound address so the connection is in stream sync.
	switch head[3] {
	case 0x01:
		_, err = io.CopyN(io.Discard, conn, 4+2)
	case 0x03:
		length := make([]byte, 1)
		if _, readErr := io.ReadFull(conn, length); readErr != nil {
			return readErr
		}
		_, err = io.CopyN(io.Discard, conn, int64(length[0])+2)
	case 0x04:
		_, err = io.CopyN(io.Discard, conn, 16+2)
	default:
		return fmt.Errorf("socks5: unknown reply address type %d", head[3])
	}
	return err
}

// socks4Handshake performs the SOCKS4 or SOCKS4a exchange.
func socks4Handshake(conn net.Conn, scheme, targetAddr string) error {
	host, portText, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return fmt.Errorf("socks4: invalid target %q", targetAddr)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return fmt.Errorf("socks4: invalid target port %q", portText)
	}

	// SOCKS4 requires a raw IPv4 target; a hostname (or IPv6) needs the
	// 4a variant, which sends the name after a placeholder address whose
	// final byte is non-zero.
	use4a := scheme == "socks4a"
	address := net.ParseIP(host)
	if address == nil || address.To4() == nil {
		if scheme == "socks4" {
			return fmt.Errorf("socks4: the target %q is not an IPv4 address", host)
		}
		use4a = true
	}

	request := []byte{0x04, 0x01}
	request = binary.BigEndian.AppendUint16(request, uint16(port))
	if use4a {
		request = append(request, 0, 0, 0, 1)
	} else {
		request = append(request, address.To4()...)
	}
	request = append(request, 0) // empty user id
	if use4a {
		request = append(request, host...)
		request = append(request, 0)
	}
	if _, err := conn.Write(request); err != nil {
		return err
	}

	reply := make([]byte, 8)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return err
	}
	if reply[1] != 90 {
		return fmt.Errorf("socks4: the proxy refused the connection (code %d)", reply[1])
	}
	return nil
}
