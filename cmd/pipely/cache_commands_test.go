package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	p "github.com/Good03/pipely/internal/pipely"
)

func TestCachedListCommands(t *testing.T) {
	dir := t.TempDir()
	config, cache := filepath.Join(dir, "settings.json"), filepath.Join(dir, "cache.json")
	if _, e := executeCLI(t, "--config", config, "context", "use", "example", "services"); e != nil {
		t.Fatal(e)
	}
	if _, e := executeCLI(t, "--config", config, "--cache", cache, "pipeline", "list", "--cached"); e == nil || !strings.Contains(e.Error(), "pipely fetch") {
		t.Fatalf("missing cache error = %v", e)
	}
	if e := p.UpdateCache(cache, func(c *p.Cache) {
		c.SetProjects("example", []p.Project{{Id: "p1", Name: "services"}}, time.Now())
		c.SetCatalog("example", "services", p.PipelineCatalog{
			Pipelines:    []p.Pipeline{{Id: 7, Name: "orders", Repository: &p.Repo{Id: "r1", Name: "Orders"}}, {Id: 8, Name: "web"}},
			Repositories: []p.Repo{{Id: "r1", Name: "Orders"}},
		}, time.Now())
	}); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		args []string
		want string
		not  string
	}{
		{[]string{"pipeline", "list", "--cached"}, "web", ""},
		{[]string{"pipeline", "list", "--cached", "--repo", "Orders"}, "orders", "web"},
		{[]string{"repo", "list", "--cached"}, "Orders", ""},
		{[]string{"context", "projects", "--cached"}, "services", ""},
	} {
		args := append([]string{"--config", config, "--cache", cache}, tc.args...)
		text, e := executeCLI(t, args...)
		if e != nil || !strings.Contains(text, tc.want) || (tc.not != "" && strings.Contains(text, tc.not)) {
			t.Errorf("%v: %q %v", tc.args, text, e)
		}
	}
}

func TestFetchRequiresContext(t *testing.T) {
	dir := t.TempDir()
	_, e := executeCLI(t, "--config", filepath.Join(dir, "none.json"), "--cache", filepath.Join(dir, "cache.json"), "fetch")
	if e == nil || !strings.Contains(e.Error(), "context use") {
		t.Fatalf("fetch without context = %v", e)
	}
}
