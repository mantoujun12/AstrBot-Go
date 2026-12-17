//go:build linux

package process

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func sampleProcessTreeUsage(rootPID uint32) ([]processCpuTime, *uint64) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, nil
	}
	children := make(map[uint32][]uint32)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid64, err := strconv.ParseUint(entry.Name(), 10, 32)
		if err != nil || pid64 > 1<<32-1 {
			continue
		}
		pid := uint32(pid64)
		_, ppid, _, _, _, _, _, ok := readProcStat(pid)
		if ok {
			children[ppid] = append(children[ppid], pid)
		}
	}
	tree := []uint32{rootPID}
	for index := 0; index < len(tree); index++ {
		tree = append(tree, children[tree[index]]...)
	}
	times := make([]processCpuTime, 0, len(tree))
	var totalMemory uint64
	memoryAvailable := false
	pageSize := uint64(os.Getpagesize())
	for _, pid := range tree {
		utime, _, stime, startTime, _, _, _, ok := readProcStat(pid)
		if !ok {
			continue
		}
		times = append(times, processCpuTime{
			key:   processKey{pid: pid, startedAt: startTime},
			cpuNs: (utime + stime) * 10_000_000,
		})
		if residentPages, ok := readProcResidentPages(pid); ok {
			totalMemory += residentPages * pageSize
			memoryAvailable = true
		}
	}
	var memory *uint64
	if memoryAvailable {
		value := totalMemory
		memory = &value
	}
	return times, memory
}

func readProcStat(pid uint32) (utime uint64, ppid uint32, stime uint64, startTime uint64, _ uint64, _ uint64, _ uint64, ok bool) {
	content, err := os.ReadFile(filepath.Join("/proc", strconv.FormatUint(uint64(pid), 10), "stat"))
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, false
	}
	text := string(content)
	end := strings.LastIndex(text, ")")
	if end < 0 || end+2 > len(text) {
		return 0, 0, 0, 0, 0, 0, 0, false
	}
	fields := strings.Fields(text[end+2:])
	if len(fields) < 20 {
		return 0, 0, 0, 0, 0, 0, 0, false
	}
	parse := func(index int) uint64 {
		value, err := strconv.ParseUint(fields[index], 10, 64)
		if err != nil {
			return 0
		}
		return value
	}
	ppidValue, err := strconv.ParseUint(fields[1], 10, 32)
	if err != nil || ppidValue > 1<<32-1 {
		return 0, 0, 0, 0, 0, 0, 0, false
	}
	return parse(11), uint32(ppidValue), parse(12), parse(19), 0, 0, 0, true
}

func readProcResidentPages(pid uint32) (uint64, bool) {
	content, err := os.ReadFile(filepath.Join("/proc", strconv.FormatUint(uint64(pid), 10), "statm"))
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(string(content))
	if len(fields) < 2 {
		return 0, false
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0, false
	}
	return pages, true
}
