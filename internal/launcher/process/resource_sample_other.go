//go:build !windows && !linux && !darwin

package process

func sampleProcessTreeUsage(uint32) ([]processCpuTime, *uint64) {
	return nil, nil
}
