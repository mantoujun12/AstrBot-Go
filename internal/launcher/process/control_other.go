//go:build !windows && !unix

package process

import "fmt"

func supportsExecutablePathCheck() bool                           { return false }
func isProcessAlive(uint32) bool                                  { return false }
func getProcessExecutablePath(uint32) (string, bool)              { return "", false }
func resolveProcessExecutablePathNow(path string) (string, error) { return path, nil }
func executablePathsMatch(expected, actual string) bool           { return expected == actual }
func forceKill(pid uint32) error {
	return errProcess(fmt.Sprintf("force kill unsupported on this platform (pid %d)", pid))
}
func gracefulSignal(pid uint32, _ string) error {
	return errProcess(fmt.Sprintf("graceful signal unsupported on this platform (pid %d)", pid))
}
