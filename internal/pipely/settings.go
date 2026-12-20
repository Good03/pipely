package pipely

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

type Context struct {
	Org     string `json:"org"`
	Project string `json:"project"`
}
type Group struct {
	Name    string       `json:"name"`
	Org     string       `json:"org"`
	Project string       `json:"project"`
	Branch  string       `json:"branch,omitempty"`
	Members []RunOptions `json:"members"`
}

func ReadSettings(path string) (Config, error) {
	c, err := LoadConfig(path)
	if os.IsNotExist(err) {
		return Config{Version: 2, Auth: "az"}, nil
	}
	if err != nil {
		return c, err
	}
	if c.Auth == "" {
		if c.PAT != "" {
			c.Auth = "pat"
		} else {
			c.Auth = "az"
		}
	}
	if c.Org != "" && c.Project != "" {
		c.RememberContext(c.Org, c.Project)
	}
	return c, nil
}

func (c *Config) RememberContext(org, project string) {
	for _, x := range c.Contexts {
		if x.Org == org && x.Project == project {
			c.Org = org
			c.Project = project
			return
		}
	}
	c.Contexts = append(c.Contexts, Context{org, project})
	c.Org = org
	c.Project = project
}

func SaveSettings(path string, c Config) error {
	// Migrate a legacy plaintext PAT before removing it from the configuration.
	if c.PAT != "" {
		origin := c.LegacyPATOrg
		if origin == "" {
			origin = c.Org
		}
		if err := StorePAT(origin, c.PAT); err != nil {
			return fmt.Errorf("migrate legacy PAT to credential store: %w; configuration was not changed", err)
		}
		c.PAT = ""
	}
	c.markSaved()
	return writeJSONAtomic(path, c)
}

// writeJSONAtomic writes v as indented JSON through a temporary file and a
// rename, so readers never see a partially written file.
func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pipely-*.json")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// markSaved applies the normalisation that SaveSettings writes to disk,
// so in-memory copies match the saved file.
func (c *Config) markSaved() {
	c.PAT = ""
	c.LegacyPATOrg = ""
	c.Version = 2
}

func StorePAT(org, pat string) error {
	if strings.TrimSpace(org) == "" || strings.TrimSpace(pat) == "" {
		return fmt.Errorf("organization and PAT are required")
	}
	return keyring.Set("pipely", org, pat)
}
func (g Group) inContext(org, project string) bool {
	return g.Org == org && g.Project == project
}

// GroupsInContext returns the groups saved for the selected organization and project.
func (c Config) GroupsInContext() []Group {
	groups := []Group{}
	for _, g := range c.Groups {
		if g.inContext(c.Org, c.Project) {
			groups = append(groups, g)
		}
	}
	return groups
}

func FindGroup(c Config, name string) (Group, error) {
	for _, g := range c.Groups {
		if g.Name == name && g.inContext(c.Org, c.Project) {
			return g, nil
		}
	}
	return Group{}, fmt.Errorf("group %q not found in %s/%s", name, c.Org, c.Project)
}
func PutGroup(c *Config, g Group) error {
	if strings.TrimSpace(g.Name) == "" || g.Org == "" || g.Project == "" || len(g.Members) == 0 {
		return fmt.Errorf("group name, context and at least one pipeline are required")
	}
	seen := map[int]bool{}
	for _, m := range g.Members {
		if m.PipelineID <= 0 || seen[m.PipelineID] {
			return fmt.Errorf("pipeline IDs must be positive and unique")
		}
		seen[m.PipelineID] = true
	}
	groups := append([]Group(nil), c.Groups...)
	for i, x := range groups {
		if x.Name == g.Name && x.inContext(g.Org, g.Project) {
			groups[i] = g
			c.Groups = groups
			return nil
		}
	}
	c.Groups = append(groups, g)
	return nil
}

// DeleteGroup removes a group from the selected organization and project.
// It builds a new slice so copies of the configuration are not modified.
func (c *Config) DeleteGroup(name string) error {
	if _, err := FindGroup(*c, name); err != nil {
		return err
	}
	groups := make([]Group, 0, len(c.Groups))
	for _, g := range c.Groups {
		if g.Name != name || !g.inContext(c.Org, c.Project) {
			groups = append(groups, g)
		}
	}
	c.Groups = groups
	return nil
}

// UpsertMember replaces the member with the same pipeline ID, or appends it.
func (g *Group) UpsertMember(opts RunOptions) {
	members := append([]RunOptions(nil), g.Members...)
	for i, m := range members {
		if m.PipelineID == opts.PipelineID {
			members[i] = opts
			g.Members = members
			return
		}
	}
	g.Members = append(members, opts)
}
