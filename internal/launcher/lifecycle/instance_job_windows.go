//go:build windows

package lifecycle

import (
	"sync/atomic"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

func prepareInstanceOwnership(pid uint32) (process.InstanceOwnership, *atomic.Bool, error) {
	job, err := platform.CreateInstanceJob()
	if err != nil {
		return nil, nil, apperr.Process(err.Error())
	}
	if err := job.AssignProcess(pid); err != nil {
		_ = job.Close()
		return nil, nil, apperr.Process(err.Error())
	}
	return job, &atomic.Bool{}, nil
}

func closeInstanceOwnership(ownership process.InstanceOwnership) {
	if ownership != nil {
		_ = ownership.Close()
	}
}
