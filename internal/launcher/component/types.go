package component

import (
	"context"
	"sync"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/net"
)

// ComponentID identifies a managed runtime component.
type ComponentID string

const (
	ComponentPython ComponentID = "python"
	ComponentNodejs ComponentID = "nodejs"
	ComponentUV     ComponentID = "uv"
)

// ParseComponentID maps a frontend component id to a ComponentID.
func ParseComponentID(value string) (ComponentID, bool) {
	switch value {
	case "python":
		return ComponentPython, true
	case "nodejs":
		return ComponentNodejs, true
	case "uv":
		return ComponentUV, true
	default:
		return "", false
	}
}

// DirName returns the directory name under components/.
func (id ComponentID) DirName() string {
	return string(id)
}

// DisplayName returns the human-readable component name.
func (id ComponentID) DisplayName() string {
	switch id {
	case ComponentPython:
		return "Python"
	case ComponentNodejs:
		return "Node.js (LTS)"
	case ComponentUV:
		return "uv"
	default:
		return string(id)
	}
}

// RuntimeStatus is the status of one runtime inside a component.
type RuntimeStatus struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Installed bool    `json:"installed"`
	Version   *string `json:"version"`
}

// ComponentStatus is the status of one component sent to the frontend.
type ComponentStatus struct {
	ID          string          `json:"id"`
	Installed   bool            `json:"installed"`
	DisplayName string          `json:"display_name"`
	Description string          `json:"description"`
	Runtimes    []RuntimeStatus `json:"runtimes"`
}

// ComponentsSnapshot contains every component status in display order.
type ComponentsSnapshot struct {
	Components []ComponentStatus `json:"components"`
}

// ComponentActionResult reports the outcome of a component mutation.
type ComponentActionResult struct {
	Key      string   `json:"key"`
	Versions []string `json:"versions"`
	Message  string   `json:"message"`
}

// Result keys translated by the frontend.
const (
	ResultAlreadyInstalled = "components.result.alreadyInstalled"
	ResultInstalled        = "components.result.installed"
	ResultUninstalled      = "components.result.uninstalled"
	ResultNotInstalled     = "components.result.notInstalled"
	ResultReinstalled      = "components.result.reinstalled"
)

func newResult(key, message string) ComponentActionResult {
	return ComponentActionResult{Key: key, Versions: []string{}, Message: message}
}

func resultWithVersions(key string, versions []string, message string) ComponentActionResult {
	copied := make([]string, len(versions))
	copy(copied, versions)
	return ComponentActionResult{Key: key, Versions: copied, Message: message}
}

type componentDescriptor struct {
	id          ComponentID
	description string
	isInstalled func() bool
}

var componentDescriptors = []componentDescriptor{
	{ComponentPython, "Python 3.10 / 3.12 运行时", IsPythonComponentInstalled},
	{ComponentNodejs, "Node.js 运行时", IsNodejsInstalled},
	{ComponentUV, "uv / uvx 包管理工具", IsUVInstalled},
}

// componentLock serializes snapshot probes against component directory
// mutations (Windows locks in-use executables).
var componentLock sync.Mutex

// BuildComponentsSnapshot probes every component and its runtimes.
func BuildComponentsSnapshot() ComponentsSnapshot {
	componentLock.Lock()
	defer componentLock.Unlock()

	components := make([]ComponentStatus, 0, len(componentDescriptors))
	for _, descriptor := range componentDescriptors {
		components = append(components, ComponentStatus{
			ID:          descriptor.id.DirName(),
			Installed:   descriptor.isInstalled(),
			DisplayName: descriptor.id.DisplayName(),
			Description: descriptor.description,
			Runtimes:    buildRuntimeStatuses(descriptor.id),
		})
	}
	return ComponentsSnapshot{Components: components}
}

func buildRuntimeStatuses(id ComponentID) []RuntimeStatus {
	switch id {
	case ComponentPython:
		runtimes := make([]RuntimeStatus, 0, len(pythonRuntimeVersions))
		for _, runtime := range pythonRuntimeVersions {
			runtimeID := runtime.id
			runtimes = append(runtimes, RuntimeStatus{
				ID:        runtimeID,
				Label:     runtime.label,
				Installed: isPythonRuntimeInstalled(runtimeID),
				Version: CachedRuntimeVersion("python/"+runtimeID, func() *string {
					return PythonRuntimeVersion(runtimeID)
				}),
			})
		}
		return runtimes
	case ComponentNodejs:
		return []RuntimeStatus{{
			ID:        "nodejs",
			Label:     ComponentNodejs.DisplayName(),
			Installed: IsNodejsInstalled(),
			Version:   CachedRuntimeVersion("nodejs/nodejs", DetectNodejsVersion),
		}}
	case ComponentUV:
		return []RuntimeStatus{{
			ID:        "uv",
			Label:     ComponentUV.DisplayName(),
			Installed: IsUVInstalled(),
			Version:   CachedRuntimeVersion("uv/uv", DetectUVVersion),
		}}
	default:
		return []RuntimeStatus{}
	}
}

// InstallComponent installs a component if it is not already present.
func InstallComponent(ctx context.Context, client *net.Client, id ComponentID, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	var result ComponentActionResult
	var err error
	switch id {
	case ComponentPython:
		result, err = installPython(ctx, client, emit)
	case ComponentNodejs:
		result, err = installNodejs(ctx, client, emit)
	case ComponentUV:
		result, err = installUV(ctx, client, emit)
	default:
		return ComponentActionResult{}, apperr.Other("Unknown component: " + string(id))
	}
	InvalidateVersionCache()
	return result, err
}

// ReinstallComponent downloads and replaces a component, overwriting any
// existing installation.
func ReinstallComponent(ctx context.Context, client *net.Client, id ComponentID, emit DownloadProgressEmitter) (ComponentActionResult, error) {
	var result ComponentActionResult
	var err error
	switch id {
	case ComponentPython:
		result, err = reinstallPython(ctx, client, emit)
	case ComponentNodejs:
		result, err = reinstallNodejs(ctx, client, emit)
	case ComponentUV:
		result, err = reinstallUV(ctx, client, emit)
	default:
		return ComponentActionResult{}, apperr.Other("Unknown component: " + string(id))
	}
	InvalidateVersionCache()
	return result, err
}

// UninstallComponent removes a component's directory.
func UninstallComponent(id ComponentID) (ComponentActionResult, error) {
	// Directory removal must not overlap snapshot probes (Windows locks
	// in-use executables).
	componentLock.Lock()
	defer componentLock.Unlock()
	var result ComponentActionResult
	var err error
	switch id {
	case ComponentPython:
		result, err = uninstallPython()
	case ComponentNodejs:
		result, err = uninstallNodejs()
	case ComponentUV:
		result, err = uninstallUV()
	default:
		return ComponentActionResult{}, apperr.Other("Unknown component: " + string(id))
	}
	InvalidateVersionCache()
	return result, err
}
