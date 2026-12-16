// Package instance owns instance records, discovery, and runtime lifecycle.
package instance

// SourceInfo is the metadata of one registered discovery source.
type SourceInfo struct {
	ID       string `json:"id"`
	TitleKey string `json:"title_key"`
}

// registeredSources mirrors the built-in discovery registry order from the
// previous backend so settings render sources in a stable order.
var registeredSources = []SourceInfo{
	{ID: "launcher", TitleKey: "settings.instances.sources.launcher"},
	{ID: "docker", TitleKey: "settings.instances.sources.docker"},
	{ID: "uv_tool", TitleKey: "settings.instances.sources.uv_tool"},
	{ID: "dir_scan", TitleKey: "settings.instances.sources.dir_scan"},
}

// RegisteredSources returns the metadata of the built-in discovery sources.
func RegisteredSources() []SourceInfo {
	sources := make([]SourceInfo, len(registeredSources))
	copy(sources, registeredSources)
	return sources
}

// IsRegisteredSource reports whether id names a registered discovery source.
func IsRegisteredSource(id string) bool {
	for _, source := range registeredSources {
		if source.ID == id {
			return true
		}
	}
	return false
}
