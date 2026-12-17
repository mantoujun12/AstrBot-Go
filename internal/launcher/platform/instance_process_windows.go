//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procIsProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// InstanceJob is a kill-on-close Windows Job Object assigned to one launched
// instance. Closing its handle terminates processes still in the job.
type InstanceJob struct {
	mu     sync.Mutex
	handle windows.Handle
	closed bool
}

// CreateInstanceJob creates a Job Object configured to kill assigned
// processes when its final handle is closed.
func CreateInstanceJob() (*InstanceJob, error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("Failed to create job object: %w", err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		handle,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)),
		uint32(unsafe.Sizeof(limits)),
	); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, fmt.Errorf("Failed to configure job object kill-on-close: %w", err)
	}
	return &InstanceJob{handle: handle}, nil
}

// AssignProcess puts pid into the job. AssignProcessToJobObject requires
// PROCESS_SET_QUOTA and PROCESS_TERMINATE on the process handle.
func (j *InstanceJob) AssignProcess(pid uint32) error {
	if j == nil {
		return fmt.Errorf("Failed to assign PID %d to job object: job object is nil", pid)
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return fmt.Errorf("Failed to open PID %d for job object assignment: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(process) }()

	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.handle == 0 {
		return fmt.Errorf("Failed to assign PID %d to job object: job object is closed", pid)
	}
	if err := windows.AssignProcessToJobObject(j.handle, process); err != nil {
		return fmt.Errorf("Failed to assign PID %d to job object: %w", pid, err)
	}
	return nil
}

// ContainsProcess reports whether an open process handle belongs to the job.
func (j *InstanceJob) ContainsProcess(process windows.Handle) bool {
	if j == nil || process == 0 || process == windows.InvalidHandle {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.handle == 0 {
		return false
	}
	var member int32
	result, _, _ := procIsProcessInJob.Call(
		uintptr(process),
		uintptr(j.handle),
		uintptr(unsafe.Pointer(&member)),
	)
	return result != 0 && member != 0
}

// Close releases the job handle. Closing the last launcher-owned handle
// terminates remaining processes in the job.
func (j *InstanceJob) Close() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return nil
	}
	j.closed = true
	handle := j.handle
	j.handle = 0
	if handle == 0 {
		return nil
	}
	return windows.CloseHandle(handle)
}

// PrepareInstanceProcess puts a hosted instance in its own process group and
// suppresses its console window.
func PrepareInstanceProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 | 0x00000200
}
