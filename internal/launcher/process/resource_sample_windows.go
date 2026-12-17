//go:build windows

package process

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func filetimeToUint64(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

var (
	psapiDLL                 = syscall.NewLazyDLL("psapi.dll")
	procGetProcessMemoryInfo = psapiDLL.NewProc("GetProcessMemoryInfo")
)

func sampleProcessTreeUsage(rootPID uint32) ([]processCpuTime, *uint64) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	children := make(map[uint32][]uint32)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil, nil
	}
	for {
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}

	tree := []uint32{rootPID}
	for index := 0; index < len(tree); index++ {
		tree = append(tree, children[tree[index]]...)
	}

	times := make([]processCpuTime, 0, len(tree))
	var totalMemory uint64
	memoryAvailable := false
	for _, pid := range tree {
		handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		var creation, exitTime, kernelTime, userTime windows.Filetime
		if err := windows.GetProcessTimes(handle, &creation, &exitTime, &kernelTime, &userTime); err == nil {
			cpuNs := (filetimeToUint64(kernelTime) + filetimeToUint64(userTime)) * 100
			started := filetimeToUint64(creation)
			times = append(times, processCpuTime{
				key:   processKey{pid: pid, startedAt: started},
				cpuNs: cpuNs,
			})
		}
		var counters processMemoryCounters
		counters.CB = uint32(unsafe.Sizeof(counters))
		if result, _, _ := procGetProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.CB)); result != 0 {
			totalMemory += uint64(counters.PrivateUsage)
			memoryAvailable = true
		}
		_ = windows.CloseHandle(handle)
	}
	if len(times) == 0 && !memoryAvailable {
		return times, nil
	}
	var memory *uint64
	if memoryAvailable {
		value := totalMemory
		memory = &value
	}
	return times, memory
}
