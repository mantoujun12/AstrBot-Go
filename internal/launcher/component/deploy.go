package component

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/network"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/proxy"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

// BuildInstancePath builds the PATH environment value for an instance:
// venv_bin -> uv dir -> nodejs shim dir -> optional system PATH.
func BuildInstancePath(venvPython string, ignoreExternalPath bool) (string, error) {
	venvBin := filepath.Dir(venvPython)
	pathsList := []string{venvBin}

	if IsUVInstalled() {
		uvDir, err := paths.ComponentDir("uv")
		if err != nil {
			return "", apperr.Io(err.Error())
		}
		pathsList = append(pathsList, uvDir)
	}

	nodejsDir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	if _, err := os.Stat(paths.NodeExePath(nodejsDir)); err == nil {
		shimDir, err := paths.NodeJSShimDir()
		if err != nil {
			return "", apperr.Io(err.Error())
		}
		pathsList = append(pathsList, shimDir)
	}

	if !ignoreExternalPath {
		for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
			if entry == "" {
				continue
			}
			duplicate := false
			for _, existing := range pathsList {
				if existing == entry {
					duplicate = true
					break
				}
			}
			if !duplicate {
				pathsList = append(pathsList, entry)
			}
		}
	}
	return strings.Join(pathsList, string(os.PathListSeparator)), nil
}

// BuildNodejsEnvVars builds component-isolated Node.js environment variables.
// Each npm config variable is emitted in upper and lower case.
func BuildNodejsEnvVars() []proxy.EnvVar {
	nodejsDir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return []proxy.EnvVar{}
	}
	if _, err := os.Stat(paths.NodeExePath(nodejsDir)); err != nil {
		return []proxy.EnvVar{}
	}
	npmPrefix, err := paths.NodeJSNpmPrefix()
	if err != nil {
		return []proxy.EnvVar{}
	}
	npmCache, err := paths.NodeJSNpmCache()
	if err != nil {
		return []proxy.EnvVar{}
	}
	if err := os.MkdirAll(npmPrefix, 0o755); err != nil {
		slog.Warn("Failed to create npm prefix directory " + redact.PathName(npmPrefix) + ": " + err.Error())
	}
	if err := os.MkdirAll(npmCache, 0o755); err != nil {
		slog.Warn("Failed to create npm cache directory " + redact.PathName(npmCache) + ": " + err.Error())
	}
	modulesDir := paths.NpmPrefixModulesDir(npmPrefix)
	vars := make([]proxy.EnvVar, 0, 14)
	pushBoth := func(upper, lower, value string) {
		vars = append(vars, proxy.EnvVar{Key: upper, Value: value})
		vars = append(vars, proxy.EnvVar{Key: lower, Value: value})
	}
	pushBoth("NODE_PATH", "node_path", modulesDir)
	pushBoth("NPM_CONFIG_PREFIX", "npm_config_prefix", npmPrefix)
	pushBoth("NPM_CONFIG_CACHE", "npm_config_cache", npmCache)
	globalNpmrc := filepath.Join(npmPrefix, "etc", "npmrc")
	pushBoth("NPM_CONFIG_GLOBALCONFIG", "npm_config_globalconfig", globalNpmrc)
	pushBoth("NPM_CONFIG_NPM_GLOBALCONFIG", "npm_config_npm_globalconfig", globalNpmrc)
	userNpmrc := filepath.Join(npmPrefix, ".npmrc")
	pushBoth("NPM_CONFIG_USERCONFIG", "npm_config_userconfig", userNpmrc)
	if cfg, err := config.LoadConfig(); err == nil {
		if registry := network.NpmRegistry(cfg.NpmRegistry); registry != "" {
			pushBoth("NPM_CONFIG_REGISTRY", "npm_config_registry", registry)
		}
	}
	return vars
}

// GenerateShims writes node/npm/npx wrapper scripts that inject envVars and
// prepend the component bin directories to PATH.
func GenerateShims(envVars []proxy.EnvVar) (string, error) {
	shimDir, err := paths.NodeJSShimDir()
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		return "", apperr.Io("Failed to create shim dir: " + err.Error())
	}
	nodejsDir, err := paths.ComponentDir("nodejs")
	if err != nil {
		return "", apperr.Io(err.Error())
	}
	npmPrefix := nodejsDir
	modulesBin := filepath.Join(paths.NpmPrefixModulesDir(npmPrefix), ".bin")
	prefixBin := paths.NpmPrefixBinDir(npmPrefix)
	nodeBin := paths.NodeBinDir(nodejsDir)
	realNode := paths.NodeExePath(nodejsDir)
	realNpm := paths.NpmExePath(nodejsDir)
	realNpx := paths.NpxExePath(nodejsDir)
	pathDirs := dedupPaths([]string{modulesBin, prefixBin, nodeBin})

	tools := []string{"node", "npm", "npx"}
	reals := []string{realNode, realNpm, realNpx}
	for index, tool := range tools {
		if runtime.GOOS == "windows" {
			if err := generateCmdShim(shimDir, tool, reals[index], envVars, pathDirs); err != nil {
				return "", err
			}
			if err := generatePS1Shim(shimDir, tool, reals[index], envVars, pathDirs); err != nil {
				return "", err
			}
		} else {
			if err := generateShShim(shimDir, tool, reals[index], envVars, pathDirs); err != nil {
				return "", err
			}
		}
	}
	return shimDir, nil
}

func dedupPaths(pathsList []string) []string {
	result := make([]string, 0, len(pathsList))
	for _, entry := range pathsList {
		duplicate := false
		for _, existing := range result {
			if existing == entry {
				duplicate = true
				break
			}
		}
		if !duplicate {
			result = append(result, entry)
		}
	}
	return result
}

func shellEscape(value string) string {
	return strings.ReplaceAll(value, "'", "'\\''")
}

func generateShShim(shimDir, tool, realBin string, envVars []proxy.EnvVar, pathDirs []string) error {
	var script strings.Builder
	script.WriteString("#!/bin/sh\n")
	for _, variable := range envVars {
		script.WriteString("export " + variable.Key + "='" + shellEscape(variable.Value) + "'\n")
	}
	script.WriteString("export PATH=")
	for index, dir := range pathDirs {
		if index > 0 {
			script.WriteString(":")
		}
		script.WriteString("'" + shellEscape(dir) + "'")
	}
	script.WriteString(":\"$PATH\"\n")
	script.WriteString("exec '" + shellEscape(realBin) + "' \"$@\"\n")

	path := filepath.Join(shimDir, tool)
	tempPath, file, err := fsopsCreatePrivateTemp(path, "shim")
	if err != nil {
		return apperr.Io("Failed to create shim " + redact.PathName(path) + ": " + err.Error())
	}
	_, writeErr := file.WriteString(script.String())
	chmodErr := file.Chmod(0o700)
	closeErr := file.Close()
	if writeErr != nil || chmodErr != nil || closeErr != nil {
		_ = os.Remove(tempPath)
		writeErr = firstError(writeErr, chmodErr, closeErr)
		return apperr.Io("Failed to write shim " + redact.PathName(path) + ": " + writeErr.Error())
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return apperr.Io("Failed to write shim " + redact.PathName(path) + ": " + err.Error())
	}
	return nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func cmdQuotedLiteral(value string) (string, error) {
	if strings.Contains(value, `"`) {
		return "", apperr.Config("Windows Node.js shims cannot use values containing double quotes or control characters")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return "", apperr.Config("Windows Node.js shims cannot use values containing double quotes or control characters")
		}
	}
	return strings.ReplaceAll(value, "%", "%%"), nil
}

func generateCmdShim(shimDir, tool, realBin string, envVars []proxy.EnvVar, pathDirs []string) error {
	var script strings.Builder
	script.WriteString("@echo off\r\nsetlocal DisableDelayedExpansion\r\n")
	for _, variable := range envVars {
		value, err := cmdQuotedLiteral(variable.Value)
		if err != nil {
			return err
		}
		script.WriteString("set \"" + variable.Key + "=" + value + "\"\r\n")
	}
	pathPrefix := make([]string, 0, len(pathDirs))
	for _, dir := range pathDirs {
		value, err := cmdQuotedLiteral(dir)
		if err != nil {
			return err
		}
		pathPrefix = append(pathPrefix, value)
	}
	script.WriteString("set \"PATH=" + strings.Join(pathPrefix, ";") + ";%PATH%\"\r\n")
	realBinLiteral, err := cmdQuotedLiteral(realBin)
	if err != nil {
		return err
	}
	script.WriteString("\"" + realBinLiteral + "\" %*\r\n")
	path := filepath.Join(shimDir, tool+".cmd")
	if err := os.WriteFile(path, []byte(script.String()), 0o666); err != nil {
		return apperr.Io("Failed to write shim " + redact.PathName(path) + ": " + err.Error())
	}
	return nil
}

func ps1SingleQuotedLiteral(value string) string {
	var literal strings.Builder
	for _, ch := range value {
		if ch == '\'' || ch == '\u2018' || ch == '\u2019' || ch == '\u201a' || ch == '\u201b' {
			literal.WriteRune(ch)
		}
		literal.WriteRune(ch)
	}
	return literal.String()
}

func generatePS1Shim(shimDir, tool, realBin string, envVars []proxy.EnvVar, pathDirs []string) error {
	var script strings.Builder
	script.WriteString("\ufeff")
	for _, variable := range envVars {
		script.WriteString("$env:" + variable.Key + " = '" + ps1SingleQuotedLiteral(variable.Value) + "'\r\n")
	}
	pathPrefix := make([]string, 0, len(pathDirs))
	for _, dir := range pathDirs {
		pathPrefix = append(pathPrefix, ps1SingleQuotedLiteral(dir))
	}
	script.WriteString("$env:PATH = '" + strings.Join(pathPrefix, ";") + ";' + $env:PATH\r\n")
	script.WriteString("& '" + ps1SingleQuotedLiteral(realBin) + "' @args\r\n")
	path := filepath.Join(shimDir, tool+".ps1")
	if err := os.WriteFile(path, []byte(script.String()), 0o666); err != nil {
		return apperr.Io("Failed to write shim " + redact.PathName(path) + ": " + err.Error())
	}
	return nil
}

func fsopsCreatePrivateTemp(path, tag string) (string, *os.File, error) {
	tempPath, err := fsops.UniqueSiblingPath(path, tag)
	if err != nil {
		return "", nil, err
	}
	file, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", nil, err
	}
	_ = file.Chmod(0o600)
	return tempPath, file, nil
}

func setChildEnv(cmd *exec.Cmd, updates map[string]string, remove ...string) {
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	blocked := map[string]struct{}{}
	mark := func(key string) {
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		blocked[key] = struct{}{}
	}
	for _, key := range remove {
		mark(key)
	}
	for key := range updates {
		mark(key)
	}
	filtered := make([]string, 0, len(env)+len(updates))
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
	for key, value := range updates {
		filtered = append(filtered, key+"="+value)
	}
	cmd.Env = filtered
}

// CreateVenv creates a virtual environment with the Python runtime matching
// the AstrBot version.
func CreateVenv(ctx context.Context, venvDir, version string) error {
	pythonExe, err := GetPythonForVersion(version)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(venvDir); statErr == nil {
		if _, pyErr := os.Stat(paths.VenvPython(venvDir)); pyErr == nil {
			return nil
		}
		if err := os.RemoveAll(venvDir); err != nil {
			return apperr.Python("Failed to remove corrupted venv: " + err.Error())
		}
	}
	cmd := exec.CommandContext(ctx, pythonExe, "-m", "venv", venvDir)
	platform.HideWindow(cmd)
	_, err = cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return apperr.Python("Failed to create venv: " + redact.Text(strings.TrimSpace(string(exitErr.Stderr))))
		}
		slog.Error("Failed to create venv: " + err.Error())
		return apperr.Python("Failed to create venv: " + err.Error())
	}
	slog.Debug("Venv created: " + redact.PathName(venvDir))
	return nil
}

func proxyEnvVarsBestEffort(cfg *config.AppConfig, contextLabel string) []proxy.EnvVar {
	vars, err := proxy.BuildProxyEnvVars(cfg)
	if err != nil {
		slog.Warn("Failed to prepare proxy env for " + contextLabel + ", fallback to no proxy: " + redact.Text(err.Error()))
		return []proxy.EnvVar{}
	}
	return vars
}

// PipInstallRequirements installs an instance's requirements.txt with pip.
func PipInstallRequirements(ctx context.Context, venvPython, corePath string, cfg *config.AppConfig) error {
	requirementsPath := filepath.Join(corePath, "requirements.txt")
	if _, err := os.Stat(requirementsPath); err != nil {
		return nil
	}
	defaultIndex := network.DefaultIndex(cfg)
	newPath, err := BuildInstancePath(venvPython, cfg.IgnoreExternalPath)
	if err != nil {
		return err
	}
	proxyVars := proxyEnvVarsBestEffort(cfg, "pip install")
	cmd := exec.CommandContext(ctx, venvPython, "-m", "pip", "install", "-r", requirementsPath, "-i", defaultIndex)
	setChildEnv(cmd, map[string]string{"PATH": newPath}, "PYTHONHOME")
	proxy.ApplyProxyEnv(cmd, proxyVars)
	platform.HideWindow(cmd)
	_, err = cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return apperr.Python("Failed to install requirements: " + redact.Text(strings.TrimSpace(string(exitErr.Stderr))))
		}
		return apperr.Python("Failed to install requirements: " + err.Error())
	}
	return nil
}

// UVSync synchronizes an instance's dependencies with uv.
func UVSync(ctx context.Context, venvPython, venvDir, coreDir string, cfg *config.AppConfig) error {
	uvExe, err := GetUVExecutable()
	if err != nil {
		return err
	}
	cacheDir, err := paths.UVCacheDir()
	if err != nil {
		return apperr.Io(err.Error())
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return apperr.Io("Failed to create uv cache dir: " + err.Error())
	}
	defaultIndex := network.DefaultIndex(cfg)
	newPath, err := BuildInstancePath(venvPython, cfg.IgnoreExternalPath)
	if err != nil {
		return err
	}
	proxyVars := proxyEnvVarsBestEffort(cfg, "uv sync")
	cmd := exec.CommandContext(ctx, uvExe,
		"sync", "--active", "--no-managed-python", "--no-python-downloads", "--inexact",
		"--python", venvPython, "--cache-dir", cacheDir, "--default-index", defaultIndex)
	cmd.Dir = coreDir
	setChildEnv(cmd, map[string]string{"PATH": newPath, "VIRTUAL_ENV": venvDir}, "PYTHONHOME")
	proxy.ApplyProxyEnv(cmd, proxyVars)
	platform.HideWindow(cmd)
	_, err = cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return apperr.Python("uv sync failed: " + redact.Text(strings.TrimSpace(string(exitErr.Stderr))))
		}
		return apperr.Python("Failed to run uv sync: " + err.Error())
	}
	return nil
}
