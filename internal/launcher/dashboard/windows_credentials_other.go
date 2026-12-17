//go:build !windows

package dashboard

import "time"

// postCredential leaves credential posts on the existing HTTP client path on
// non-Windows platforms.
func (p *credentialPeer) postCredential(_ instanceEndpoint, _ string, _ *string, _ any, _ time.Duration) (int, []byte, bool, error) {
	return 0, nil, false, nil
}
