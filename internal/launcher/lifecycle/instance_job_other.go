//go:build !windows

package lifecycle

import (
	"sync/atomic"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

func prepareInstanceOwnership(uint32) (process.InstanceOwnership, *atomic.Bool, error) {
	return nil, nil, nil
}

func closeInstanceOwnership(process.InstanceOwnership) {}
