package proxy

import (
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
)

var proxyEnvKeys = [][2]string{
	{"ALL_PROXY", "all_proxy"},
	{"HTTP_PROXY", "http_proxy"},
	{"HTTPS_PROXY", "https_proxy"},
	{"NO_PROXY", "no_proxy"},
}

// EnvVar is one environment variable pair injected into child processes.
type EnvVar struct {
	Key   string
	Value string
}

// BuildProxyEnvVars builds proxy environment variables for child processes.
// Priority: app config > environment > system proxy.
func BuildProxyEnvVars(cfg *config.AppConfig) ([]EnvVar, error) {
	settings, err := ResolveProxyFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		return []EnvVar{}, nil
	}
	values := map[string]string{
		"all":   settings.AllProxy,
		"http":  settings.HTTPProxy,
		"https": settings.HTTPSProxy,
		"no":    settings.NoProxy,
	}
	slots := []string{"all", "http", "https", "no"}
	vars := make([]EnvVar, 0, len(proxyEnvKeys)*2)
	for index, keys := range proxyEnvKeys {
		value := strings.TrimSpace(values[slots[index]])
		if value == "" {
			continue
		}
		for _, key := range keys {
			vars = append(vars, EnvVar{Key: key, Value: value})
		}
	}
	return vars, nil
}

// ApplyProxyEnv removes inherited proxy variables and injects vars, matching
// the previous backend's child-process environment isolation.
func ApplyProxyEnv(cmd *exec.Cmd, vars []EnvVar) {
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	blocked := map[string]struct{}{}
	for _, keys := range proxyEnvKeys {
		for _, key := range keys {
			if runtime.GOOS == "windows" {
				blocked[strings.ToLower(key)] = struct{}{}
			} else {
				blocked[key] = struct{}{}
			}
		}
	}
	filtered := make([]string, 0, len(env)+len(vars))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		lookup := key
		if runtime.GOOS == "windows" {
			lookup = strings.ToLower(key)
		}
		if _, skip := blocked[lookup]; skip {
			continue
		}
		filtered = append(filtered, entry)
	}
	for _, variable := range vars {
		filtered = append(filtered, variable.Key+"="+variable.Value)
	}
	cmd.Env = filtered
}
