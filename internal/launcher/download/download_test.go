package download

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
)

func TestParseSHA256SumsHandlesStandardAndBinaryMarkers(t *testing.T) {
	content := `
9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08  node-v22.10.0-win-x64.zip
2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae *uv-x86_64-pc-windows-msvc.zip
not-a-digest  broken-entry
abc123  too-short
`
	sums := ParseSHA256Sums(content)
	if len(sums) != 2 {
		t.Fatalf("sums len = %d, want 2", len(sums))
	}
	digest, ok := SHA256FromSums(content, "node-v22.10.0-win-x64.zip")
	if !ok || digest != "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" {
		t.Errorf("node digest = %q, ok = %v", digest, ok)
	}
	digest, ok = SHA256FromSums(content, "uv-x86_64-pc-windows-msvc.zip")
	if !ok || digest != "2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae" {
		t.Errorf("uv digest = %q, ok = %v", digest, ok)
	}
	if _, ok := SHA256FromSums(content, "missing.zip"); ok {
		t.Error("missing archive found a digest")
	}
}

func TestDownloadByteLimitUsesExpectedSizeOrGlobalCap(t *testing.T) {
	if got := downloadByteLimit(nil); got != maxDownloadBytes {
		t.Errorf("downloadByteLimit(nil) = %d, want %d", got, maxDownloadBytes)
	}
	small := uint64(1024)
	if got := downloadByteLimit(&ExpectedIntegrity{Size: &small}); got != small {
		t.Errorf("downloadByteLimit(small) = %d, want %d", got, small)
	}
	large := maxDownloadBytes + 1
	if got := downloadByteLimit(&ExpectedIntegrity{Size: &large}); got != maxDownloadBytes {
		t.Errorf("downloadByteLimit(large) = %d, want %d", got, maxDownloadBytes)
	}
}

func TestDownloadAbortsStreamExceedingExpectedSizeAndRemovesTemp(t *testing.T) {
	const bodySize = 1 << 20
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := bytes.Repeat([]byte("a"), 32*1024)
		for written := 0; written < bodySize; written += len(chunk) {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	expected := uint64(1024)
	integrity := &ExpectedIntegrity{Size: &expected}
	client := &net.Client{HTTP: server.Client()}

	tempFile, err := os.CreateTemp(t.TempDir(), "inner")
	if err != nil {
		t.Fatal(err)
	}
	tempName := tempFile.Name()
	defer func() {
		_ = tempFile.Close()
		_ = os.Remove(tempName)
	}()
	_, innerErr := downloadFileInner(context.Background(), client, server.URL, tempFile, integrity, nil)
	var innerAppErr *apperr.Error
	if !errors.As(innerErr, &innerAppErr) || innerAppErr.Code() != apperr.CodeNetwork {
		t.Fatalf("inner err = %v, want network error", innerErr)
	}
	if closeErr := tempFile.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	info, err := os.Stat(tempName)
	if err != nil {
		t.Fatal(err)
	}
	if uint64(info.Size()) > expected {
		t.Errorf("wrote %d bytes before aborting, limit %d", info.Size(), expected)
	}

	dest := filepath.Join(t.TempDir(), "archive.zip")
	err = DownloadFileVerified(context.Background(), client, server.URL, dest, integrity, nil)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code() != apperr.CodeNetwork {
		t.Fatalf("err = %v, want network error", err)
	}
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary files not removed: %v", entries)
	}
}

func TestDownloadFileWithFallbacksStopsWhenControlCancelled(t *testing.T) {
	control, err := Acquire("cancel-fallback-test")
	if err != nil {
		t.Fatal(err)
	}
	defer Release("cancel-fallback-test")

	var firstHits, secondHits atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstHits.Add(1)
		_, _ = w.Write([]byte("first"))
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		_, _ = w.Write([]byte("second"))
	}))
	defer second.Close()

	var progressKeys []string
	opts := &Options{
		ID:      "cancel-fallback-test",
		Control: control,
		Emit: func(progress Progress) {
			progressKeys = append(progressKeys, progress.MessageKey)
			if progress.MessageKey == MessageStarting.Key() {
				control.Cancel()
			}
		},
	}
	dest := filepath.Join(t.TempDir(), "archive.zip")
	err = DownloadFileWithFallbacks(context.Background(), &net.Client{HTTP: first.Client()}, []string{first.URL, second.URL}, dest, nil, opts)

	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code() != apperr.CodeDownloadCancelled {
		t.Fatalf("err = %v, want download cancelled", err)
	}
	if got := firstHits.Load(); got != 1 {
		t.Errorf("first URL hits = %d, want 1", got)
	}
	if got := secondHits.Load(); got != 0 {
		t.Errorf("second URL hits = %d, want 0", got)
	}
	for _, key := range progressKeys {
		if key == MessageAccelerationFallback.Key() {
			t.Errorf("fallback progress emitted after cancellation: %v", progressKeys)
		}
	}
	if len(progressKeys) == 0 || progressKeys[len(progressKeys)-1] != MessageCancelled.Key() {
		t.Errorf("progress keys = %v, want last %q", progressKeys, MessageCancelled.Key())
	}
}

func TestDownloadFileWithFallbacksSkipsRetryWhenCancelledDuringFailure(t *testing.T) {
	control, err := Acquire("cancel-failure-test")
	if err != nil {
		t.Fatal(err)
	}
	defer Release("cancel-failure-test")

	var firstHits, secondHits atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstHits.Add(1)
		control.Cancel()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		_, _ = w.Write([]byte("second"))
	}))
	defer second.Close()

	progressKeys := make([]string, 0)
	opts := &Options{
		ID:      "cancel-failure-test",
		Control: control,
		Emit: func(progress Progress) {
			progressKeys = append(progressKeys, progress.MessageKey)
		},
	}
	dest := filepath.Join(t.TempDir(), "archive.zip")
	err = DownloadFileWithFallbacks(context.Background(), &net.Client{HTTP: first.Client()}, []string{first.URL, second.URL}, dest, nil, opts)

	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code() != apperr.CodeDownloadCancelled {
		t.Fatalf("err = %v, want download cancelled", err)
	}
	if got := firstHits.Load(); got != 1 {
		t.Errorf("first URL hits = %d, want 1", got)
	}
	if got := secondHits.Load(); got != 0 {
		t.Errorf("second URL hits = %d, want 0", got)
	}
	for _, key := range progressKeys {
		if key == MessageAccelerationFallback.Key() {
			t.Errorf("fallback progress emitted after cancellation: %v", progressKeys)
		}
	}
}
