// Package dashboard implements authenticated access to an AstrBot instance's
// dashboard and chat streaming API without exposing credential secrets to the
// webview.
package dashboard

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/desktop"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	launcherNet "github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/secrets"
)

const (
	listTimeout           = 30 * time.Second
	desktopSessionTimeout = 5 * time.Second
	maxMediaBytes         = 32 << 20
	maxUploadBytes        = 32 << 20
	maxRedirects          = 10
	maxExportEventBytes   = 1 << 20
	userAgent             = "astrbot-go/1.0.0 (+https://github.com/AstrBotDevs/astrbot-launcher)"
	sourceDesktop         = "desktop"
	sourceCredentials     = "credentials"
)

var chatMethods = map[string]bool{"GET": true, "POST": true, "PATCH": true, "DELETE": true}
var readOnlyRoutes = []string{
	"/api/v1/providers",
	"/api/v1/configs",
	"/api/v1/personas",
	"/api/v1/commands",
	"/api/v1/config-profiles",
	"/api/v1/config-routes",
}

// WebuiSession is an authenticated session handed to the embedded WebUI tab.
type WebuiSession struct {
	Token    string `json:"token"`
	Username string `json:"username"`
	Source   string `json:"source"`
}

// ChatMediaPayload carries one media file as base64 for the chat UI.
type ChatMediaPayload struct {
	Mime   string `json:"mime"`
	Base64 string `json:"base64"`
}

// ChatUploadedFile is the dashboard's upload response.
type ChatUploadedFile struct {
	AttachmentID string `json:"attachment_id"`
	Filename     string `json:"filename"`
	Type         string `json:"type"`
}

// ChatStreamEvent matches the pinned frontend stream event shape.
type ChatStreamEvent struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id,omitempty"`
	Text      string `json:"text,omitempty"`
	Chain     string `json:"chain,omitempty"`
	Data      any    `json:"data,omitempty"`
	Message   string `json:"message,omitempty"`
}

type dashboardScope struct {
	baseURL        string
	username       string
	passwordDigest [sha256.Size]byte
}

var dashboardPasswordKey struct {
	once sync.Once
	key  []byte
	err  error
}

func dashboardPasswordDigest(password string) ([sha256.Size]byte, error) {
	dashboardPasswordKey.once.Do(func() {
		dashboardPasswordKey.key = make([]byte, 32)
		_, dashboardPasswordKey.err = rand.Read(dashboardPasswordKey.key)
	})
	if dashboardPasswordKey.err != nil {
		return [sha256.Size]byte{}, apperr.Other("Failed to initialize dashboard session identity")
	}
	// A per-process HMAC identifies the authentication scope without retaining
	// the plaintext password or an unkeyed password hash in the session cache.
	mac := hmac.New(sha256.New, dashboardPasswordKey.key)
	_, _ = mac.Write([]byte(password))
	var result [sha256.Size]byte
	copy(result[:], mac.Sum(nil))
	return result, nil
}

func (s dashboardScope) equal(other dashboardScope) bool {
	if s.baseURL != other.baseURL || s.username != other.username {
		return false
	}
	return subtle.ConstantTimeCompare(s.passwordDigest[:], other.passwordDigest[:]) == 1
}

type dashboardSession struct {
	scope dashboardScope
	mu    sync.Mutex
	token *string
}

// AuthState caches dashboard JWT sessions per instance and auth scope.
type AuthState struct {
	mu       sync.Mutex
	sessions map[string]*dashboardSession
}

func NewAuthState() *AuthState { return &AuthState{sessions: map[string]*dashboardSession{}} }

var globalAuth = NewAuthState()

// Invalidate drops the cached dashboard session for a deleted instance.
func Invalidate(instanceID string) { globalAuth.invalidate(instanceID) }

func (a *AuthState) invalidate(instanceID string) {
	a.mu.Lock()
	delete(a.sessions, instanceID)
	a.mu.Unlock()
}

type instanceEndpoint struct {
	host              string
	port              uint16
	username          string
	passwordKey       string
	passwordPlaintext string
	peer              *credentialPeer
}

func (e instanceEndpoint) resolvePassword() string {
	return secrets.ResolveSecret(e.passwordKey, e.passwordPlaintext)
}

func (e instanceEndpoint) hasCredentials() bool {
	return strings.TrimSpace(e.username) != "" && secrets.HasSecret(e.passwordKey, e.passwordPlaintext)
}

func normalizeHost(host string) string {
	value := strings.TrimSpace(host)
	if value == "" || value == "0.0.0.0" || value == "::" || value == "[::]" || strings.EqualFold(value, "localhost") {
		return "127.0.0.1"
	}
	if strings.Contains(value, ":") && !(strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]")) {
		return "[" + value + "]"
	}
	return value
}

func isLoopbackHost(host string) bool {
	value := strings.Trim(strings.TrimSpace(host), "[]")
	if strings.EqualFold(value, "localhost") {
		return true
	}
	ip := net.ParseIP(value)
	return ip != nil && ip.IsLoopback()
}

func baseURL(host string, port uint16) string {
	host = normalizeHost(host)
	if isLoopbackHost(host) {
		if strings.HasPrefix(host, "[") {
			return fmt.Sprintf("http://%s:%d", host, port)
		}
		return fmt.Sprintf("http://%s:%d", host, port)
	}
	return fmt.Sprintf("https://%s:%d", host, port)
}

func endpointFor(manager *process.ProcessManager, instanceID string) (instanceEndpoint, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return instanceEndpoint{}, err
	}
	manifest, err := config.LoadManifest()
	if err != nil {
		return instanceEndpoint{}, err
	}
	record, ok := manifest.Instances[instanceID]
	if !ok {
		return instanceEndpoint{}, apperr.InstanceNotFound(instanceID)
	}
	port := record.Port
	if manager != nil {
		if info, found := manager.GetRuntimeInfo()[instanceID]; found && info.Kind == process.RuntimeLive {
			port = info.Port
		}
	}
	return instanceEndpoint{
		host:              normalizeHost(record.Host),
		port:              port,
		username:          strings.TrimSpace(record.DashboardUsername),
		passwordKey:       secrets.InstanceDashboardPasswordKey(instanceID),
		passwordPlaintext: record.DashboardPassword,
		peer:              newCredentialPeer(manager, instanceID),
	}, nil
}

func dashboardRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return http.ErrUseLastResponse
	}
	origin := via[0].URL
	if req.URL.Scheme != origin.Scheme || req.URL.Host != origin.Host {
		return http.ErrUseLastResponse
	}
	return nil
}

func newDashboardClient(host string, cfg *config.AppConfig) (*http.Client, error) {
	var built *launcherNet.Client
	var err error
	if isLoopbackHost(host) {
		built, err = launcherNet.BuildDownloadClientWithProxy(nil)
	} else {
		if cfg == nil {
			return nil, networkError("Dashboard request failed")
		}
		built, err = network.BuildDownloadClientFromConfig(cfg)
	}
	if err != nil {
		return nil, err
	}
	built.HTTP.CheckRedirect = dashboardRedirectPolicy
	return built.HTTP, nil
}

func buildClient(host string) (*http.Client, error) {
	if isLoopbackHost(host) {
		return newDashboardClient(host, nil)
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}
	return newDashboardClient(host, &cfg)
}

func (a *AuthState) resolve(manager *process.ProcessManager, instanceID string) (instanceEndpoint, *dashboardSession, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	endpoint, err := endpointFor(manager, instanceID)
	if err != nil {
		return instanceEndpoint{}, nil, err
	}
	digest, err := dashboardPasswordDigest(endpoint.resolvePassword())
	if err != nil {
		return instanceEndpoint{}, nil, err
	}
	scope := dashboardScope{
		baseURL:        baseURL(endpoint.host, endpoint.port),
		username:       strings.TrimSpace(endpoint.username),
		passwordDigest: digest,
	}
	if existing, ok := a.sessions[instanceID]; ok && existing.scope.equal(scope) {
		return endpoint, existing, nil
	}
	session := &dashboardSession{scope: scope}
	a.sessions[instanceID] = session
	return endpoint, session, nil
}

func (s *dashboardSession) cached() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == nil {
		return ""
	}
	return *s.token
}

func (s *dashboardSession) store(token string) {
	s.mu.Lock()
	s.token = &token
	s.mu.Unlock()
}

func (s *dashboardSession) clear(token string) {
	s.mu.Lock()
	if s.token != nil && *s.token == token {
		s.token = nil
	}
	s.mu.Unlock()
}

type apiEnvelope struct {
	Status  string          `json:"status"`
	Message *string         `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func networkError(detail string) error { return apperr.Network(detail) }

func parseEnvelopeData(body []byte, target any) error {
	var envelope apiEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return networkError("Dashboard returned an invalid response")
	}
	if envelope.Status == "error" {
		message := ""
		if envelope.Message != nil {
			message = strings.TrimSpace(*envelope.Message)
		}
		if message == "" {
			message = "Dashboard request failed"
		}
		return networkError(message)
	}
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return networkError("Dashboard returned no data")
	}
	if err := json.Unmarshal(envelope.Data, target); err != nil {
		return networkError("Dashboard returned an invalid response")
	}
	return nil
}

func parseLoginResponse(body []byte) (string, error) {
	var value map[string]any
	_ = json.Unmarshal(body, &value)
	data, _ := value["data"].(map[string]any)
	if totp, _ := data["totp_required"].(bool); totp {
		return "", networkError("Two-factor authentication is not supported by the launcher")
	}
	if token, _ := data["token"].(string); strings.TrimSpace(token) != "" {
		return strings.TrimSpace(token), nil
	}
	if message, _ := value["message"].(string); strings.TrimSpace(message) != "" {
		return "", networkError(strings.TrimSpace(message))
	}
	return "", networkError("Dashboard login failed")
}

func credentialPost(endpoint instanceEndpoint, path string, secret *string, body any, timeout time.Duration) (int, []byte, error) {
	if status, content, handled, err := endpoint.peer.postCredential(endpoint, path, secret, body, timeout); handled {
		return status, content, err
	}
	payload, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL(endpoint.host, endpoint.port)+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, networkError("Dashboard request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if secret != nil {
		req.Header.Set(desktop.DesktopSessionHeader, *secret)
	}
	client, err := buildClient(endpoint.host)
	if err != nil {
		return 0, nil, networkError("Dashboard request failed")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, networkError("AstrBot dashboard is unreachable")
	}
	defer func() { _ = resp.Body.Close() }()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, networkError("Dashboard stream failed")
	}
	return resp.StatusCode, content, nil
}

func login(endpoint instanceEndpoint) (string, error) {
	username := strings.TrimSpace(endpoint.username)
	password := endpoint.resolvePassword()
	if username == "" || password == "" {
		return "", networkError("Dashboard credentials are missing")
	}
	status, body, err := credentialPost(endpoint, "/api/auth/login", nil, map[string]string{
		"username": username,
		"password": password,
	}, listTimeout)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", networkError("Unsupported AstrBot dashboard version")
	}
	return parseLoginResponse(body)
}

func parseDesktopSessionResponse(body []byte) (string, string, error) {
	var data struct {
		Token    string  `json:"token"`
		Username *string `json:"username"`
	}
	if err := parseEnvelopeData(body, &data); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(data.Token) == "" || data.Username == nil || strings.TrimSpace(*data.Username) == "" {
		return "", "", networkError("Dashboard stream failed")
	}
	return data.Token, strings.TrimSpace(*data.Username), nil
}

func desktopSessionExchange(endpoint instanceEndpoint, secret string) (string, string, error) {
	_, body, err := credentialPost(endpoint, desktop.DesktopSessionEndpoint, &secret, map[string]any{}, desktopSessionTimeout)
	if err != nil {
		return "", "", err
	}
	return parseDesktopSessionResponse(body)
}

func tokenFor(session *dashboardSession, endpoint instanceEndpoint) (string, error) {
	if token := session.cached(); token != "" {
		return token, nil
	}
	token, err := login(endpoint)
	if err != nil {
		return "", err
	}
	session.store(token)
	return token, nil
}

func statusFailure(status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusUnauthorized:
		return networkError("Dashboard login failed")
	case status == http.StatusForbidden:
		return networkError("Dashboard access forbidden")
	case status == http.StatusNotFound:
		return networkError("Unsupported AstrBot dashboard version")
	default:
		return networkError(fmt.Sprintf("HTTP %d: Dashboard stream failed", status))
	}
}

func authorizedDo(session *dashboardSession, endpoint instanceEndpoint, build func(token string) (*http.Request, error)) (*http.Response, error) {
	token, err := tokenFor(session, endpoint)
	if err != nil {
		return nil, err
	}
	req, err := build(token)
	if err != nil {
		return nil, networkError("Dashboard request failed")
	}
	client, err := buildClient(endpoint.host)
	if err != nil {
		return nil, networkError("Dashboard request failed")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, networkError("AstrBot dashboard is unreachable")
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}
	_ = resp.Body.Close()
	session.clear(token)
	token, err = login(endpoint)
	if err != nil {
		return nil, err
	}
	session.store(token)
	req, err = build(token)
	if err != nil {
		return nil, networkError("Dashboard request failed")
	}
	client, err = buildClient(endpoint.host)
	if err != nil {
		return nil, networkError("Dashboard request failed")
	}
	resp, err = client.Do(req)
	if err != nil {
		return nil, networkError("AstrBot dashboard is unreachable")
	}
	if resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		session.clear(token)
		return nil, networkError("Dashboard login failed")
	}
	return resp, nil
}

func manualLoginError() error {
	return apperr.New(apperr.CodeNetwork, map[string]string{
		"detail": "Manual sign-in is required in the WebUI",
		"reason": "webui_manual_login",
	})
}

// GetWebuiSession resolves a WebUI session, preferring the desktop session
// exchange and falling back to stored dashboard credentials.
func GetWebuiSession(manager *process.ProcessManager, instanceID string) (WebuiSession, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return WebuiSession{}, err
	}
	endpoint, err := endpointFor(manager, instanceID)
	if err != nil {
		return WebuiSession{}, err
	}
	live := false
	if manager != nil {
		if info, ok := manager.GetRuntimeInfo()[instanceID]; ok && info.Kind == process.RuntimeLive {
			live = true
		}
	}
	if !live {
		return WebuiSession{}, apperr.InstanceNotRunning()
	}
	secret, hasSecret := desktop.Stored(instanceID)
	if hasSecret {
		if token, username, err := desktopSessionExchange(endpoint, secret); err == nil {
			return WebuiSession{Token: token, Username: username, Source: sourceDesktop}, nil
		} else if !shouldFallbackAfterDesktopExchange(err) {
			return WebuiSession{}, err
		}
	}
	if !endpoint.hasCredentials() {
		return WebuiSession{}, manualLoginError()
	}
	token, err := login(endpoint)
	if err != nil {
		return WebuiSession{}, err
	}
	return WebuiSession{Token: token, Username: strings.TrimSpace(endpoint.username), Source: sourceCredentials}, nil
}

func isDotSegment(segment string) bool {
	lower := strings.ToLower(segment)
	switch lower {
	case ".", "..", "%2e", "%2e%2e", ".%2e", "%2e.":
		return true
	default:
		return false
	}
}

func validateRequestPathShape(path, pathOnly string) error {
	reject := func() error { return networkError("Dashboard access forbidden") }
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return reject()
	}
	if strings.Contains(pathOnly, "\\") {
		return reject()
	}
	lower := strings.ToLower(pathOnly)
	if strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") {
		return reject()
	}
	for _, segment := range strings.Split(pathOnly, "/") {
		if isDotSegment(segment) {
			return reject()
		}
	}
	return nil
}

func validateProxyTarget(method, path string) error {
	withoutQuery := strings.SplitN(path, "?", 2)[0]
	pathOnly := strings.SplitN(withoutQuery, "#", 2)[0]
	if err := validateRequestPathShape(path, pathOnly); err != nil {
		return err
	}
	if strings.HasPrefix(pathOnly, "/api/v1/chat/") {
		if chatMethods[method] {
			return nil
		}
		return networkError("Dashboard access forbidden")
	}
	for _, route := range readOnlyRoutes {
		if pathOnly == route || strings.HasPrefix(pathOnly, route+"/") {
			if method == http.MethodGet {
				return nil
			}
			return networkError("Dashboard access forbidden")
		}
	}
	return networkError("Dashboard access forbidden")
}

func validateMediaPath(path string) error {
	beforeQuery, query, _ := strings.Cut(path, "?")
	pathOnly := strings.SplitN(beforeQuery, "#", 2)[0]
	if err := validateRequestPathShape(path, pathOnly); err != nil {
		return err
	}
	if pathOnly == "/api/v1/files/content" {
		for _, pair := range strings.Split(query, "&") {
			if strings.HasPrefix(pair, "filename=") && len(pair) > len("filename=") {
				return nil
			}
		}
		return networkError("Dashboard access forbidden")
	}
	segments := strings.Split(pathOnly, "/")
	if len(segments) == 6 && segments[1] == "api" && segments[2] == "v1" && segments[3] == "files" && segments[4] != "" && segments[5] == "content" {
		return nil
	}
	return networkError("Dashboard access forbidden")
}

// DashboardApiRequest proxies allow-listed authenticated dashboard requests.
func DashboardApiRequest(manager *process.ProcessManager, instanceID, method, path string, body any) (any, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return nil, err
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if err := validateProxyTarget(method, path); err != nil {
		return nil, err
	}
	endpoint, session, err := globalAuth.resolve(manager, instanceID)
	if err != nil {
		return nil, err
	}
	var payload []byte
	if body != nil && method != http.MethodGet {
		payload, _ = json.Marshal(body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	resp, err := authorizedDo(session, endpoint, func(token string) (*http.Request, error) {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, baseURL(endpoint.host, endpoint.port)+path, reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := statusFailure(resp.StatusCode); err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	var result any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, networkError("Dashboard stream failed")
	}
	return result, nil
}

// ChatFetchMedia returns one media file base64 encoded.
func ChatFetchMedia(manager *process.ProcessManager, instanceID, path string) (ChatMediaPayload, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return ChatMediaPayload{}, err
	}
	if err := validateMediaPath(path); err != nil {
		return ChatMediaPayload{}, err
	}
	endpoint, session, err := globalAuth.resolve(manager, instanceID)
	if err != nil {
		return ChatMediaPayload{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	resp, err := authorizedDo(session, endpoint, func(token string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL(endpoint.host, endpoint.port)+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		return req, nil
	})
	if err != nil {
		return ChatMediaPayload{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := statusFailure(resp.StatusCode); err != nil {
		return ChatMediaPayload{}, err
	}
	if resp.ContentLength > maxMediaBytes {
		return ChatMediaPayload{}, networkError("Dashboard stream failed")
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil || len(content) > maxMediaBytes {
		return ChatMediaPayload{}, networkError("Dashboard stream failed")
	}
	mime := resp.Header.Get("Content-Type")
	if mime == "" {
		mime = "application/octet-stream"
	}
	return ChatMediaPayload{Mime: mime, Base64: base64.StdEncoding.EncodeToString(content)}, nil
}

func validUploadFilename(filename string) bool {
	if filename == "" || len(filename) > 255 || filename == "." || filename == ".." || strings.ContainsAny(filename, "/\\") {
		return false
	}
	for _, char := range filename {
		if unicode.IsControl(char) {
			return false
		}
	}
	return true
}

// ChatUploadFile uploads one attachment through the dashboard file API.
func ChatUploadFile(manager *process.ProcessManager, instanceID, filename, contentType, encoded string) (ChatUploadedFile, error) {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return ChatUploadedFile{}, err
	}
	filename = strings.TrimSpace(filename)
	if !validUploadFilename(filename) || len(encoded) > ((maxUploadBytes+2)/3)*4 {
		return ChatUploadedFile{}, networkError("Dashboard access forbidden")
	}
	bytesData, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(bytesData) > maxUploadBytes {
		return ChatUploadedFile{}, networkError("Dashboard access forbidden")
	}
	contentType = strings.TrimSpace(contentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if _, _, err := mimeParseMediaType(contentType); err != nil {
		return ChatUploadedFile{}, networkError("Dashboard access forbidden")
	}
	multipartBody, multipartType, err := buildUploadMultipart(filename, contentType, bytesData)
	if err != nil {
		return ChatUploadedFile{}, networkError("Dashboard stream failed")
	}
	endpoint, session, err := globalAuth.resolve(manager, instanceID)
	if err != nil {
		return ChatUploadedFile{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	resp, err := authorizedDo(session, endpoint, func(token string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL(endpoint.host, endpoint.port)+"/api/v1/files", bytes.NewReader(multipartBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", multipartType)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		return req, nil
	})
	if err != nil {
		return ChatUploadedFile{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := statusFailure(resp.StatusCode); err != nil {
		return ChatUploadedFile{}, err
	}
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return ChatUploadedFile{}, networkError("Dashboard stream failed")
	}
	var uploaded ChatUploadedFile
	if err := parseEnvelopeData(content, &uploaded); err != nil {
		return ChatUploadedFile{}, err
	}
	if strings.TrimSpace(uploaded.AttachmentID) == "" || strings.TrimSpace(uploaded.Filename) == "" {
		return ChatUploadedFile{}, networkError("Dashboard stream failed")
	}
	switch uploaded.Type {
	case "image", "file", "record", "video":
	default:
		return ChatUploadedFile{}, networkError("Dashboard stream failed")
	}
	return uploaded, nil
}

func mimeParseMediaType(value string) (string, map[string]string, error) {
	return mime.ParseMediaType(value)
}

func buildUploadMultipart(filename, contentType string, data []byte) ([]byte, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	disposition := mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename})
	if disposition == "" {
		return nil, "", errors.New("invalid multipart disposition")
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", disposition)
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(data); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), writer.FormDataContentType(), nil
}

func encodePathSegment(value string) string {
	return url.PathEscape(value)
}

func validChatMessage(message any) bool {
	if _, ok := message.(string); ok {
		return true
	}
	parts, ok := message.([]any)
	if !ok || len(parts) == 0 {
		return false
	}
	for _, raw := range parts {
		part, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		kind, _ := part["type"].(string)
		switch kind {
		case "plain":
			if _, ok := part["text"].(string); !ok {
				return false
			}
		case "reply":
			if !isStringOrNumber(part["message_id"]) {
				return false
			}
			if _, ok := part["selected_text"].(string); !ok {
				return false
			}
		case "button_interaction":
			callback, _ := part["callback_data"].(string)
			if callback == "" {
				return false
			}
			if source, exists := part["source_message_id"]; exists && !isStringOrNumber(source) {
				return false
			}
		case "image", "file", "record", "video":
			hasLocator := false
			for _, key := range []string{"attachment_id", "filename"} {
				if value, exists := part[key]; exists {
					if _, ok := value.(string); !ok {
						return false
					}
					if str, _ := value.(string); str != "" {
						hasLocator = true
					}
				}
			}
			if !hasLocator {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func isStringOrNumber(value any) bool {
	switch value.(type) {
	case string, float64, int, int64:
		return true
	default:
		return false
	}
}

func hasButtonInteraction(message any) bool {
	parts, ok := message.([]any)
	if !ok {
		return false
	}
	for _, raw := range parts {
		if part, ok := raw.(map[string]any); ok {
			if kind, _ := part["type"].(string); kind == "button_interaction" {
				return true
			}
		}
	}
	return false
}

func chatFlags(enableStreaming, enableReasoning bool) map[string]any {
	return map[string]any{
		"enable_inline_genui":          true,
		"enable_default_system_prompt": true,
		"enable_streaming":             enableStreaming,
		"enable_reasoning":             enableReasoning,
	}
}

func applyModelSelection(body map[string]any, provider, model *string) {
	if provider != nil {
		body["selected_provider"] = *provider
	}
	if model != nil {
		body["selected_model"] = *model
	}
}

func createSession(session *dashboardSession, endpoint instanceEndpoint) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	url := baseURL(endpoint.host, endpoint.port) + "/api/v1/chat/sessions/new?platform_id=webchat"
	resp, err := authorizedDo(session, endpoint, func(token string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		return req, nil
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := statusFailure(resp.StatusCode); err != nil {
		return "", err
	}
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", networkError("Dashboard stream failed")
	}
	var data struct {
		SessionID string `json:"session_id"`
	}
	if err := parseEnvelopeData(content, &data); err != nil {
		return "", err
	}
	sessionID := strings.TrimSpace(data.SessionID)
	if sessionID == "" {
		return "", networkError("Dashboard stream failed")
	}
	return sessionID, nil
}

func filterOptional(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	v := strings.TrimSpace(*value)
	return &v
}

func errorEnvelopeMessage(text []byte) string {
	var envelope apiEnvelope
	if err := json.Unmarshal(text, &envelope); err == nil && envelope.Status == "error" && envelope.Message != nil && strings.TrimSpace(*envelope.Message) != "" {
		return strings.TrimSpace(*envelope.Message)
	}
	return "Dashboard stream failed"
}

type sseParser struct {
	buffer     []byte
	overflowed bool
}

func findSSESeparator(buffer []byte) (int, int) {
	for index := 0; index < len(buffer); index++ {
		if bytes.HasPrefix(buffer[index:], []byte("\r\n\r\n")) {
			return index, 4
		}
		if bytes.HasPrefix(buffer[index:], []byte("\n\n")) {
			return index, 2
		}
	}
	return -1, 0
}

func (p *sseParser) push(chunk []byte) []string {
	p.buffer = append(p.buffer, chunk...)
	payloads := make([]string, 0)
	for {
		index, sepLen := findSSESeparator(p.buffer)
		if index < 0 {
			break
		}
		event := append([]byte(nil), p.buffer[:index]...)
		p.buffer = append(p.buffer[:0], p.buffer[index+sepLen:]...)
		var data []byte
		for _, line := range bytes.Split(event, []byte("\n")) {
			line = bytes.TrimSuffix(line, []byte("\r"))
			if bytes.HasPrefix(line, []byte(":")) {
				continue
			}
			if bytes.HasPrefix(line, []byte("data:")) {
				rest := line[len("data:"):]
				if bytes.HasPrefix(rest, []byte(" ")) {
					rest = rest[1:]
				}
				if len(data) > 0 {
					data = append(data, '\n')
				}
				data = append(data, rest...)
			}
		}
		if len(data) > 0 {
			payloads = append(payloads, string(data))
		}
	}
	if len(p.buffer) > maxExportEventBytes {
		p.buffer = nil
		p.overflowed = true
	}
	return payloads
}

func mapSSEData(raw string) (ChatStreamEvent, bool) {
	var event struct {
		Type      string `json:"type"`
		SessionID string `json:"session_id"`
		Data      any    `json:"data"`
		ChainType string `json:"chain_type"`
	}
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		return ChatStreamEvent{}, false
	}
	switch event.Type {
	case "session_id":
		return ChatStreamEvent{Type: "session", SessionID: event.SessionID}, true
	case "plain":
		text, ok := event.Data.(string)
		if !ok {
			return ChatStreamEvent{}, false
		}
		return ChatStreamEvent{Type: "delta", Text: text, Chain: event.ChainType}, true
	case "agent_stats":
		return ChatStreamEvent{Type: "agent_stats", Data: event.Data}, true
	case "run_snapshot":
		return ChatStreamEvent{Type: "run_snapshot", Data: event.Data}, true
	case "complete":
		return ChatStreamEvent{Type: "complete", Data: event.Data}, true
	case "error":
		message := ""
		if data, ok := event.Data.(map[string]any); ok {
			if text, ok := data["message"].(string); ok {
				message = text
			}
		} else if data, ok := event.Data.(string); ok {
			message = data
		}
		return ChatStreamEvent{Type: "error", Message: message}, true
	case "end":
		return ChatStreamEvent{Type: "done"}, true
	default:
		return ChatStreamEvent{}, false
	}
}

func forwardChatStream(resp *http.Response, emit func(ChatStreamEvent)) {
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "json") {
		content, _ := io.ReadAll(resp.Body)
		emit(ChatStreamEvent{Type: "error", Message: errorEnvelopeMessage(content)})
		return
	}
	parser := &sseParser{}
	finished := false
	streamFailed := false
	reader := bufio.NewReader(resp.Body)
	buffer := make([]byte, 32*1024)
	for {
		read, err := reader.Read(buffer)
		if read > 0 {
			for _, data := range parser.push(buffer[:read]) {
				event, ok := mapSSEData(data)
				if !ok || event.Type == "session" {
					continue
				}
				if event.Type == "done" {
					if !finished {
						emit(event)
						finished = true
					}
				} else {
					if event.Type == "error" && event.Message == "" {
						event.Message = "Dashboard stream failed"
					}
					emit(event)
				}
			}
			if parser.overflowed {
				emit(ChatStreamEvent{Type: "error", Message: "Dashboard stream failed"})
				return
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			streamFailed = true
			break
		}
		if finished {
			break
		}
	}
	if !finished {
		if streamFailed {
			emit(ChatStreamEvent{Type: "error", Message: "AstrBot dashboard is unreachable"})
		} else {
			emit(ChatStreamEvent{Type: "done"})
		}
	}
}

func emitStreamError(emit func(ChatStreamEvent), err error) {
	detail := ""
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		detail = strings.TrimSpace(appErr.Detail())
	}
	if detail == "" {
		detail = "Dashboard stream failed"
	}
	emit(ChatStreamEvent{Type: "error", Message: detail})
}

func chatPayload(sessionID string, message any, provider, model *string, enableStreaming, enableReasoning, skipUserHistory bool, turnID, locale *string) map[string]any {
	body := map[string]any{
		"session_id":         sessionID,
		"message":            message,
		"enable_streaming":   enableStreaming,
		"flags":              chatFlags(enableStreaming, enableReasoning),
		"_skip_user_history": skipUserHistory || hasButtonInteraction(message),
	}
	if turnID != nil {
		body["_turn_id"] = *turnID
	}
	if locale != nil {
		body["locale"] = *locale
	}
	applyModelSelection(body, provider, model)
	return body
}

func regeneratePayload(provider, model *string, enableStreaming, enableReasoning bool, locale *string) map[string]any {
	body := map[string]any{
		"enable_streaming": enableStreaming,
		"flags":            chatFlags(enableStreaming, enableReasoning),
	}
	if locale != nil {
		body["locale"] = *locale
	}
	applyModelSelection(body, provider, model)
	return body
}

// ChatSendMessage sends a chat message or regenerates a turn and emits the
// dashboard stream events through emit.
func ChatSendMessage(manager *process.ProcessManager, instanceID string, sessionID *string, message any, provider, model *string, enableStreaming, enableReasoning, skipUserHistory *bool, turnID, locale, mode, targetMessageID *string, emit func(ChatStreamEvent)) error {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return err
	}
	streaming := true
	if enableStreaming != nil {
		streaming = *enableStreaming
	}
	reasoning := true
	if enableReasoning != nil {
		reasoning = *enableReasoning
	}
	skipHistory := false
	if skipUserHistory != nil {
		skipHistory = *skipUserHistory
	}
	turnID = filterOptional(turnID)
	requestLocale := filterOptional(locale)
	modeValue := ""
	if mode != nil {
		modeValue = strings.TrimSpace(*mode)
	}
	modeSend := modeValue == "" || modeValue == "send"
	regenerate := modeValue == "regenerate"
	if !modeSend && !regenerate {
		return networkError("Dashboard access forbidden")
	}
	if !validChatMessage(message) || (regenerate && !isString(message)) {
		return networkError("Dashboard access forbidden")
	}
	sessionID = filterOptional(sessionID)
	provider = filterOptional(provider)
	model = filterOptional(model)
	targetMessageID = filterOptional(targetMessageID)
	endpoint, session, err := globalAuth.resolve(manager, instanceID)
	if err != nil {
		emitStreamError(emit, err)
		return nil
	}
	if regenerate && (sessionID == nil || targetMessageID == nil) {
		emit(ChatStreamEvent{Type: "error", Message: "Dashboard stream failed"})
		return nil
	}
	var resolvedSession string
	if sessionID != nil {
		resolvedSession = *sessionID
	} else {
		created, err := createSession(session, endpoint)
		if err != nil {
			emitStreamError(emit, err)
			return nil
		}
		resolvedSession = created
	}
	emit(ChatStreamEvent{Type: "session", SessionID: resolvedSession})

	var url string
	var body map[string]any
	if regenerate {
		url = fmt.Sprintf("%s/api/v1/chat/sessions/%s/messages/%s/regenerate", baseURL(endpoint.host, endpoint.port), encodePathSegment(resolvedSession), encodePathSegment(*targetMessageID))
		body = regeneratePayload(provider, model, streaming, reasoning, requestLocale)
	} else {
		url = baseURL(endpoint.host, endpoint.port) + "/api/v1/chat"
		body = chatPayload(resolvedSession, message, provider, model, streaming, reasoning, skipHistory, turnID, requestLocale)
	}
	payload, _ := json.Marshal(body)
	resp, err := authorizedDo(session, endpoint, func(token string) (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
	if err != nil {
		emitStreamError(emit, err)
		return nil
	}
	if err := statusFailure(resp.StatusCode); err != nil {
		_ = resp.Body.Close()
		emitStreamError(emit, err)
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	forwardChatStream(resp, emit)
	return nil
}

func isString(value any) bool {
	_, ok := value.(string)
	return ok
}

// ChatResumeRun reconnects to an active chat run stream.
func ChatResumeRun(manager *process.ProcessManager, instanceID, runID string, emit func(ChatStreamEvent)) error {
	if err := instance.ValidateInstanceID(instanceID); err != nil {
		return err
	}
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return networkError("Dashboard access forbidden")
	}
	endpoint, session, err := globalAuth.resolve(manager, instanceID)
	if err != nil {
		emitStreamError(emit, err)
		return nil
	}
	url := fmt.Sprintf("%s/api/v1/chat/runs/%s/stream", baseURL(endpoint.host, endpoint.port), encodePathSegment(runID))
	resp, err := authorizedDo(session, endpoint, func(token string) (*http.Request, error) {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "text/event-stream")
		return req, nil
	})
	if err != nil {
		emitStreamError(emit, err)
		return nil
	}
	if err := statusFailure(resp.StatusCode); err != nil {
		_ = resp.Body.Close()
		emitStreamError(emit, err)
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	forwardChatStream(resp, emit)
	return nil
}
