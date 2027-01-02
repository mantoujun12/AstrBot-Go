package updater

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPickArtifactMatchesPlatformAndArch(t *testing.T) {
	arts := []artifact{
		{Filename: "other.exe", Platform: "linux", Arch: "amd64"},
		{Filename: "portable.exe", Platform: "windows", Arch: "amd64"},
	}
	got, ok := pickArtifact(arts, "windows", "amd64")
	if !ok || got.Filename != "portable.exe" {
		t.Fatalf("pickArtifact = %+v, ok=%v", got, ok)
	}
	if _, ok := pickArtifact(arts, "darwin", "arm64"); ok {
		t.Fatal("unexpected artifact for darwin/arm64")
	}
}

func TestWrapProxyHandlesTrailingSlash(t *testing.T) {
	if got := wrapProxy("", "https://github.com/a/latest.json"); got != "https://github.com/a/latest.json" {
		t.Fatalf("empty proxy changed url: %q", got)
	}
	want := "https://gh-proxy.example/https://github.com/a/latest.json"
	if got := wrapProxy("https://gh-proxy.example/", "https://github.com/a/latest.json"); got != want {
		t.Fatalf("wrapped url = %q, want %q", got, want)
	}
}

func TestParsePublicKeyRejectsMissingAndInvalidKeys(t *testing.T) {
	pub, err := parsePublicKey("")
	if err != nil || pub != nil {
		t.Fatalf("empty key = (%v, %v), want (nil, nil)", pub, err)
	}
	for _, raw := range []string{"not-a-key", "AAAA", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := parsePublicKey(raw); err == nil {
			t.Errorf("parsePublicKey(%q) unexpectedly succeeded", raw)
		}
	}
	generated, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rawKey := base64.RawStdEncoding.EncodeToString(generated)
	parsed, err := parsePublicKey(rawKey)
	if err != nil || !parsed.Equal(generated) {
		t.Fatalf("parsePublicKey(raw base64) = (%v, %v)", parsed, err)
	}
	der, err := x509.MarshalPKIXPublicKey(generated)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	parsed, err = parsePublicKey(pemKey)
	if err != nil || !parsed.Equal(generated) {
		t.Fatalf("parsePublicKey(PEM) = (%v, %v)", parsed, err)
	}
}

func TestVerifyDownloadedArtifactFailsClosed(t *testing.T) {
	payload := []byte("signed update payload")
	sha256Sum := sha256.Sum256(payload)
	sha512Sum := sha512.Sum512(payload)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, sha256Sum[:])
	valid := artifact{
		Size:          int64(len(payload)),
		DigestAlgo:    "sha256",
		Digest:        base64.StdEncoding.EncodeToString(sha256Sum[:]),
		SignatureAlgo: "ed25519",
		Signature:     base64.StdEncoding.EncodeToString(sig),
	}
	if err := verifyDownloadedArtifact(valid, pub, sha256Sum[:], sha512Sum[:]); err != nil {
		t.Fatalf("valid artifact rejected: %v", err)
	}
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		art artifact
		pub ed25519.PublicKey
	}{
		"missing key":         {art: valid, pub: nil},
		"missing signature":   {art: func() artifact { a := valid; a.Signature = ""; return a }(), pub: pub},
		"invalid signature":   {art: func() artifact { a := valid; a.Signature = "!!!"; return a }(), pub: pub},
		"wrong key":           {art: valid, pub: otherPub},
		"missing digest":      {art: func() artifact { a := valid; a.Digest = ""; return a }(), pub: pub},
		"invalid digest":      {art: func() artifact { a := valid; a.Digest = "!!!"; return a }(), pub: pub},
		"wrong digest":        {art: func() artifact { a := valid; a.Digest = base64.StdEncoding.EncodeToString(sha512Sum[:]); return a }(), pub: pub},
		"unknown digest algo": {art: func() artifact { a := valid; a.DigestAlgo = "md5"; return a }(), pub: pub},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if err := verifyDownloadedArtifact(tc.art, tc.pub, sha256Sum[:], sha512Sum[:]); err == nil {
				t.Fatal("expected verification failure")
			}
		})
	}
}

type countingReader struct {
	r    *bytes.Reader
	read int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += int64(n)
	return n, err
}

func TestSaveAndVerifyArtifactRejectsOversizeStreamDuringWrite(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "update.exe")
	payload := bytes.Repeat([]byte("A"), 1<<20)
	reader := &countingReader{r: bytes.NewReader(payload)}
	art := artifact{Filename: "update.exe", Size: 1024, DigestAlgo: "sha256", Digest: strings.Repeat("A", 44), SignatureAlgo: "ed25519", Signature: "sig"}
	err = saveAndVerifyArtifact(reader, -1, art, dest, pub, 1<<20)
	if err == nil {
		t.Fatal("oversize body unexpectedly accepted")
	}
	if reader.read > int64(art.Size)+1 {
		t.Fatalf("read %d bytes, want stop after limit+1 (%d)", reader.read, art.Size+1)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("destination exists after failed oversize download: %v", statErr)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestSaveAndVerifyArtifactRejectsOversizeUnknownLength(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "update.exe")
	const hardLimit = 4096
	reader := &countingReader{r: bytes.NewReader(bytes.Repeat([]byte("B"), hardLimit*4))}
	art := artifact{Filename: "update.exe", DigestAlgo: "sha256", Digest: "x", SignatureAlgo: "ed25519", Signature: "x"}
	if err := saveAndVerifyArtifact(reader, -1, art, dest, pub, hardLimit); err == nil {
		t.Fatal("body over hard limit unexpectedly accepted")
	}
	if reader.read > hardLimit+1 {
		t.Fatalf("read %d bytes, want at most %d", reader.read, hardLimit+1)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("destination exists after failed download: %v", statErr)
	}
}

func TestSaveAndVerifyArtifactRejectsDeclaredContentLengthOverLimit(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	reader := &countingReader{r: bytes.NewReader(bytes.Repeat([]byte("C"), 8192))}
	art := artifact{Filename: "update.exe", Size: 1024, DigestAlgo: "sha256", Digest: "x", SignatureAlgo: "ed25519", Signature: "x"}
	if err := saveAndVerifyArtifact(reader, 8192, art, filepath.Join(dir, "update.exe"), pub, 1<<20); err == nil {
		t.Fatal("oversized content length unexpectedly accepted")
	}
	if reader.read != 0 {
		t.Fatalf("read %d bytes before rejecting content length", reader.read)
	}
}

func TestSaveAndVerifyArtifactRequiresSignature(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("payload")
	sum := sha256.Sum256(payload)
	art := artifact{
		Filename:   "update.exe",
		Size:       int64(len(payload)),
		DigestAlgo: "sha256",
		Digest:     base64.StdEncoding.EncodeToString(sum[:]),
	}
	dir := t.TempDir()
	if err := saveAndVerifyArtifact(bytes.NewReader(payload), -1, art, filepath.Join(dir, "update.exe"), pub, 1<<20); err == nil {
		t.Fatal("unsigned artifact unexpectedly installed")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "update.exe")); !os.IsNotExist(statErr) {
		t.Fatalf("unsigned destination exists: %v", statErr)
	}
}

func TestResolveUpdateDestinationRejectsUnsafeFilenames(t *testing.T) {
	dir := t.TempDir()
	bad := []artifact{
		{Filename: "../../evil.exe"},
		{Filename: `..\evil.exe`},
		{Filename: "sub/evil.exe"},
		{Filename: `sub\evil.exe`},
		{Filename: `C:\evil.exe`},
		{Filename: ".."},
		{Filename: "."},
		{Filename: ".. "},
		{Filename: "evil."},
		{Filename: "NUL"},
		{Filename: "CON.exe"},
		{Filename: ""},
		{Filename: "", URL: "https://example.com/"},
		{Filename: "", URL: "https://example.com/a%2Fb.exe"},
	}
	for _, art := range bad {
		if got, err := resolveUpdateDestination(dir, art); err == nil {
			t.Errorf("unsafe artifact %+v resolved to %q", art, got)
		}
	}
	valid := artifact{Filename: "AstrBot-Setup.exe"}
	got, err := resolveUpdateDestination(dir, valid)
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(dir, "AstrBot-Setup.exe") {
		t.Fatalf("destination = %q", got)
	}
	fromURL, err := resolveUpdateDestination(dir, artifact{URL: "https://example.com/files/portable.exe?sig=1"})
	if err != nil {
		t.Fatal(err)
	}
	if fromURL != filepath.Join(dir, "portable.exe") {
		t.Fatalf("URL destination = %q", fromURL)
	}
}

func TestInstallerCommandExecutesDirectlyWithoutShell(t *testing.T) {
	installer := filepath.Join(t.TempDir(), `AstrBot & (Setup).exe`)
	if err := os.WriteFile(installer, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd, err := installerCommand(installer)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(cmd.Path), "cmd.exe") {
		t.Fatalf("installer command uses cmd.exe: %q", cmd.Path)
	}
	if cmd.Path != installer {
		t.Fatalf("command path = %q, want %q", cmd.Path, installer)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != installer || cmd.Args[1] != "/S" {
		t.Fatalf("command args = %q", cmd.Args)
	}
}

func TestPortableSwapScriptEscapesShellMetacharacters(t *testing.T) {
	newExe := `C:\Updates\AstrBot's & $(calc) ` + "`x`" + `.exe`
	current := `C:\Program Files\AstrBot's; rm -rf.exe`
	script := portableSwapScript(newExe, current, `C:\Updates\swap's.ps1`, 4242)
	escapedNew := strings.ReplaceAll(newExe, "'", "''")
	escapedCurrent := strings.ReplaceAll(current, "'", "''")
	escapedScript := `C:\Updates\swap''s.ps1`
	for _, needle := range []string{
		"Move-Item -LiteralPath '" + escapedNew + "'",
		"Destination '" + escapedCurrent + "'",
		"Start-Process -FilePath '" + escapedCurrent + "'",
		"Wait-Process -Id 4242",
		"Remove-Item -LiteralPath '" + escapedScript + "'",
	} {
		if !strings.Contains(script, needle) {
			t.Errorf("script missing %q:\n%s", needle, script)
		}
	}
	cmd := portableSwapCommand(`C:\Updates\swap.ps1`)
	if strings.Contains(strings.ToLower(cmd.Path), "cmd.exe") {
		t.Fatalf("portable swap uses cmd.exe: %q", cmd.Path)
	}
	foundFile := false
	for i, arg := range cmd.Args {
		if arg == "-File" && i+1 < len(cmd.Args) && cmd.Args[i+1] == `C:\Updates\swap.ps1` {
			foundFile = true
		}
	}
	if !foundFile {
		t.Fatalf("portable swap args = %q, want -File script path", cmd.Args)
	}
}

func TestArtifactVerificationRequiresManifestSignature(t *testing.T) {
	payload := []byte("signed update")
	digest := sha512.Sum512(payload)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := priv.Sign(nil, digest[:], &ed25519.Options{Hash: crypto.SHA512})
	if err != nil {
		t.Fatal(err)
	}
	art := artifact{
		DigestAlgo:    "sha512",
		Digest:        base64.StdEncoding.EncodeToString(digest[:]),
		SignatureAlgo: "ed25519ph",
		Signature:     base64.StdEncoding.EncodeToString(sig),
	}
	if err := verifyDownloadedArtifact(art, pub, digest[:], digest[:]); err != nil {
		t.Fatalf("valid manifest artifact rejected: %v", err)
	}
	verification, err := artifactVerification(art)
	if err != nil {
		t.Fatalf("artifactVerification: %v", err)
	}
	if verification.DigestAlgo != "sha512" || verification.SignatureAlgo != "ed25519ph" {
		t.Fatalf("verification algorithms = %+v", verification)
	}
	if !bytes.Equal(verification.Digest, digest[:]) || !bytes.Equal(verification.Signature, sig) {
		t.Fatalf("verification payload was not decoded: %+v", verification)
	}
	unsigned := art
	unsigned.Signature = ""
	if _, err := artifactVerification(unsigned); err == nil {
		t.Fatal("artifact without a signature was accepted")
	}
}

func TestReleaseForArtifactPreservesMetadataAndRejectsUnsafeNames(t *testing.T) {
	payload := []byte("signed update")
	digest := sha512.Sum512(payload)
	art := artifact{
		URL:           "https://github.com/example/releases/download/v1.2.3/AstrBot-Go_1.2.3_linux_amd64.AppImage",
		Filename:      "AstrBot-Go_1.2.3_linux_amd64.AppImage",
		Filetype:      "AppImage",
		Size:          int64(len(payload)),
		DigestAlgo:    "sha512",
		Digest:        base64.StdEncoding.EncodeToString(digest[:]),
		SignatureAlgo: "ed25519ph",
		Signature:     base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, ed25519.SignatureSize)),
	}
	m := &manifest{
		Version:     "v1.2.3",
		Channel:     "stable",
		Name:        "AstrBot Go v1.2.3",
		Notes:       "fixes",
		PublishedAt: "2026-12-17T00:00:00Z",
	}
	rel, err := releaseForArtifact(m, art, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "1.2.3" || rel.Notes != "fixes" || rel.Artifact.Filename != "AstrBot-Go_1.2.3_linux_amd64.AppImage" {
		t.Fatalf("release = %+v", rel)
	}
	if rel.Metadata[releaseArtifactURLKey] != art.URL || rel.Metadata[releasePublishedAtKey] != m.PublishedAt {
		t.Fatalf("release metadata = %+v", rel.Metadata)
	}
	if rel.Verification == nil || len(rel.Verification.Signature) != ed25519.SignatureSize {
		t.Fatalf("release verification = %+v", rel.Verification)
	}
	unsafe := art
	unsafe.Filename = "../../evil.AppImage"
	if _, err := releaseForArtifact(m, unsafe, "linux", "amd64"); err == nil {
		t.Fatal("unsafe artifact filename was accepted")
	}
}

func TestAppImageTargetRejectsPathsOutsideMount(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "AstrBot.AppImage")
	if err := os.WriteFile(image, []byte("appimage"), 0o600); err != nil {
		t.Fatal(err)
	}
	mount := filepath.Join(dir, ".mount")
	exe := filepath.Join(mount, "usr", "bin", "astrbot-go")
	if got := appImagePathFor(exe, image, mount); got != image {
		t.Fatalf("appImagePathFor = %q, want %q", got, image)
	}
	if got := appImagePathFor(filepath.Join(mount+"-evil", "astrbot-go"), image, mount); got != "" {
		t.Fatalf("mount prefix confusion accepted: %q", got)
	}
	if got := appImagePathFor(exe, filepath.Join(dir, "missing.AppImage"), mount); got != "" {
		t.Fatalf("missing AppImage accepted: %q", got)
	}
	if got := appImagePathFor(exe, mount, mount); got != "" {
		t.Fatalf("directory AppImage accepted: %q", got)
	}
	if got := appImagePathFor(exe, image, ""); got != "" {
		t.Fatalf("missing APPDIR accepted: %q", got)
	}
}

func TestMacAppBundleFindsEnclosingBundleDirectory(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "AstrBot Go.app")
	macos := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(macos, "astrbot-go")
	if err := os.WriteFile(exe, []byte("binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, ok := macAppBundle(exe)
	if !ok || got != bundle {
		t.Fatalf("macAppBundle = (%q, %v), want (%q, true)", got, ok, bundle)
	}
	if _, ok := macAppBundle(filepath.Join(root, "bin", "astrbot-go")); ok {
		t.Fatal("unbundled executable reported as app bundle")
	}
	fileBundle := filepath.Join(root, "Fake.app")
	if err := os.WriteFile(fileBundle, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := macAppBundle(fileBundle); ok {
		t.Fatal("regular file named .app reported as bundle")
	}
}

func TestRememberCheckedKeepsDownloadedArtifact(t *testing.T) {
	downloaded := artifact{Filename: "AstrBot-Setup.exe", Size: 2048, DigestAlgo: "sha256", Digest: "ZGlnZXN0"}
	info := Info{Supported: true, Available: true, CurrentVersion: "1.0.0", LatestVersion: "1.1.0"}
	svc := NewService()
	svc.pending = &pendingUpdate{info: Info{LatestVersion: "1.0.0"}, artifact: downloaded, filePath: filepath.Join(t.TempDir(), "AstrBot-Setup.exe"), installed: true}
	svc.rememberChecked(info, downloaded, true)
	if svc.pending == nil || svc.pending.filePath == "" {
		t.Fatalf("re-check discarded downloaded file path: %+v", svc.pending)
	}
	if svc.pending.info != info || !svc.pending.installed {
		t.Fatalf("re-check did not refresh info: %+v", svc.pending)
	}
}

func TestRememberCheckedReplacesPendingForDifferentArtifact(t *testing.T) {
	first := artifact{Filename: "AstrBot-Setup.exe", Size: 2048, DigestAlgo: "sha256", Digest: "ZGlnZXN0"}
	second := artifact{Filename: "AstrBot-Setup.exe", Size: 4096, DigestAlgo: "sha256", Digest: "b3RoZXI="}
	for name, art := range map[string]artifact{
		"different digest": func() artifact { a := first; a.Digest = "b3RoZXI="; return a }(),
		"different size":   second,
		"different algo":   func() artifact { a := first; a.DigestAlgo = "sha512"; return a }(),
	} {
		t.Run(name, func(t *testing.T) {
			svc := NewService()
			svc.pending = &pendingUpdate{artifact: first, filePath: filepath.Join(t.TempDir(), "AstrBot-Setup.exe")}
			svc.rememberChecked(Info{LatestVersion: "1.2.0"}, art, false)
			if svc.pending.filePath != "" {
				t.Fatalf("stale download kept for a new artifact: %+v", svc.pending)
			}
			if svc.pending.artifact != art || svc.pending.info.LatestVersion != "1.2.0" {
				t.Fatalf("pending = %+v, want %+v", svc.pending, art)
			}
		})
	}
}

func TestStreamArtifactEnforcesDeclaredAndHardLimits(t *testing.T) {
	payload := bytes.Repeat([]byte("A"), 64)
	var written bytes.Buffer
	if err := streamArtifact(bytes.NewReader(payload), -1, int64(len(payload)), &written, nil); err != nil {
		t.Fatalf("valid stream rejected: %v", err)
	}
	if !bytes.Equal(written.Bytes(), payload) {
		t.Fatal("streamed bytes differ from source")
	}
	written.Reset()
	if err := streamArtifact(bytes.NewReader(payload), -1, int64(len(payload)-1), &written, nil); err == nil {
		t.Fatal("declared size mismatch accepted")
	}
	written.Reset()
	oversize := bytes.Repeat([]byte("B"), 16)
	if err := streamArtifact(bytes.NewReader(oversize), -1, 8, &written, nil); err == nil {
		t.Fatalf("oversize stream accepted after %d bytes", written.Len())
	}
	if written.Len() > 9 {
		t.Fatalf("writer saw %d bytes, want stop after limit+1", written.Len())
	}
}
