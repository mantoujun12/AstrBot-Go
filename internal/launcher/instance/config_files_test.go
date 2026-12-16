package instance

import "testing"

func TestConfigFileNameValidation(t *testing.T) {
	valid := []string{"cmd_config.json", "mcp_server.json", "config/a.json", "config/sub.yaml", "config/x.yml"}
	for _, name := range valid {
		if err := validateConfigFileName(name); err != nil {
			t.Errorf("valid name %q rejected: %v", name, err)
		}
	}
	invalid := []string{"../cmd_config.json", "config/../a.json", "config/a.txt", "config/sub/a.json", "data_v4.db", "config\\a.json"}
	for _, name := range invalid {
		if err := validateConfigFileName(name); err == nil {
			t.Errorf("invalid name %q accepted", name)
		}
	}
}
