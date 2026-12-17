//go:build darwin

package process

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// rusageInfoV2 mirrors Darwin's rusage_info_v2 returned by proc_pid_rusage
// with flavor RUSAGE_INFO_V2, matching the previous backend's sample.
type rusageInfoV2 struct {
	UUID                [16]byte
	UserTime            uint64
	SystemTime          uint64
	PkgIdleWkups        uint64
	InterruptWkups      uint64
	Pageins             uint64
	WiredSize           uint64
	ResidentSize        uint64
	PhysFootprint       uint64
	ProcStartAbstime    uint64
	ProcExitAbstime     uint64
	ChildUserTime       uint64
	ChildSystemTime     uint64
	ChildPkgIdleWkups   uint64
	ChildInterruptWkups uint64
	ChildPageins        uint64
	ChildElapsedAbstime uint64
	DiskioBytesread     uint64
	DiskioByteswritten  uint64
}

const (
	rusageInfoV2Flavor = 2
	rusageInfoV2Size   = 160
)

var (
	procPidRusageOnce sync.Once
	procPidRusageFn   func(pid int32, flavor int32, buffer unsafe.Pointer) int32
)

func loadProcPidRusage() {
	lib, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	symbol, err := purego.Dlsym(lib, "proc_pid_rusage")
	if err != nil || symbol == 0 {
		return
	}
	purego.RegisterFunc(&procPidRusageFn, symbol)
}

func sampleProcessTreeUsage(rootPID uint32) ([]processCpuTime, *uint64) {
	if rootPID > 0x7fffffff {
		return nil, nil
	}
	procPidRusageOnce.Do(loadProcPidRusage)
	if procPidRusageFn == nil {
		return nil, nil
	}
	var usage rusageInfoV2
	if procPidRusageFn(int32(rootPID), rusageInfoV2Flavor, unsafe.Pointer(&usage)) < 0 {
		return nil, nil
	}
	times := []processCpuTime{{
		key:   processKey{pid: rootPID, startedAt: usage.ProcStartAbstime},
		cpuNs: usage.UserTime + usage.SystemTime,
	}}
	memory := usage.ResidentSize
	return times, &memory
}

var _ = [1]struct{}{}[unsafe.Sizeof(rusageInfoV2{})-rusageInfoV2Size]
