//go:build !windows && !linux

package process

func sampleProcessTreeUsage(uint32) ([]processCpuTime, *uint64) {
	return nil, nil
}
