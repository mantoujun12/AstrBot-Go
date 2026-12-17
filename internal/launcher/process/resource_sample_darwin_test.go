//go:build darwin

package process

import (
	"os"
	"testing"
	"unsafe"
)

func TestSampleProcessTreeUsageCurrentProcess(t *testing.T) {
	if unsafe.Sizeof(rusageInfoV2{}) != rusageInfoV2Size {
		t.Fatalf("rusageInfoV2 size = %d, want %d", unsafe.Sizeof(rusageInfoV2{}), rusageInfoV2Size)
	}
	pid := uint32(os.Getpid())
	times, memory := sampleProcessTreeUsage(pid)
	if len(times) != 1 || times[0].key.pid != pid || times[0].cpuNs == 0 {
		t.Fatalf("times = %+v", times)
	}
	if memory == nil || *memory == 0 {
		t.Fatalf("memory = %v, want positive", memory)
	}
}
