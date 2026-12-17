//go:build !unix

package fsops

import "os"

func privateSiblingMode(string) (os.FileMode, error) {
	return 0o666, nil
}
