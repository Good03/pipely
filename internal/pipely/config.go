package pipely

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds settings the user chooses. Data fetched from Azure DevOps is
// kept separately in the cache (see cache.go). PAT is read only to migrate a
// legacy plaintext token into the OS credential store.
type Config struct {
	Version      int       `json:"version,omitempty"`
	Auth         string    `json:"auth,omitempty"`
	Contexts     []Context `json:"contexts,omitempty"`
	Groups       []Group   `json:"groups,omitempty"`
	Org          string    `json:"org"`
	Project      string    `json:"project"`
	PAT          string    `json:"pat,omitempty"`
	LegacyPATOrg string    `json:"-"`
}

func LoadConfig(path string) (Config, error) {
	data, e := os.ReadFile(path)
	if e != nil {
		return Config{}, e
	}
	var c Config
	e = json.Unmarshal(data, &c)
	if c.PAT != "" {
		c.LegacyPATOrg = c.Org
	}
	return c, e
}

func GetConfigPath() string {
	dir, e := os.UserConfigDir()
	if e != nil {
		return filepath.Join(".pipely", "config.json")
	}
	return filepath.Join(dir, "pipely", "config.json")
}
