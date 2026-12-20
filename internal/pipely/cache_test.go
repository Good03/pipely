package pipely

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheRoundTripAndMerge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipely", "cache.json")
	now := time.Now().Truncate(time.Second)
	catalog := PipelineCatalog{Pipelines: []Pipeline{{Id: 1, Name: "orders"}}, Repositories: []Repo{{Id: "r", Name: "Orders"}}, Notice: "session only"}
	if err := UpdateCache(path, func(c *Cache) {
		c.SetProjects("org", []Project{{Id: "2", Name: "b"}, {Id: "1", Name: "a"}}, now)
		c.SetCatalog("org", "a", catalog, now)
	}); err != nil {
		t.Fatal(err)
	}
	// A second writer (another project) must keep the first writer's entries.
	if err := UpdateCache(path, func(c *Cache) {
		c.SetCatalog("org", "b", PipelineCatalog{Pipelines: []Pipeline{{Id: 2}}}, now)
	}); err != nil {
		t.Fatal(err)
	}
	c := LoadCache(path)
	projects, at, ok := c.Projects("org")
	if !ok || len(projects) != 2 || projects[0].Name != "a" || !at.Equal(now) {
		t.Fatalf("projects = %+v %v %v", projects, at, ok)
	}
	got, _, ok := c.Catalog("org", "a")
	if !ok || len(got.Pipelines) != 1 || got.Repositories[0].Name != "Orders" || got.Notice != "" {
		t.Fatalf("catalog a = %+v %v", got, ok)
	}
	if _, _, ok := c.Catalog("org", "b"); !ok {
		t.Fatal("second write dropped project b")
	}
	if _, _, ok := c.Catalog("other", "a"); ok {
		t.Fatal("catalog leaked across organizations")
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "secret") || strings.Contains(string(data), "session only") {
		t.Fatalf("cache stored unexpected data: %s", data)
	}
}

func TestLoadCacheIgnoresMissingCorruptAndOldFiles(t *testing.T) {
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "corrupt.json")
	old := filepath.Join(dir, "old.json")
	os.WriteFile(corrupt, []byte("{not json"), 0600)
	os.WriteFile(old, []byte(`{"version":0,"orgs":{"org":{"projectsFetchedAt":"2026-01-01T00:00:00Z","projects":[{"name":"a"}]}}}`), 0600)
	for _, path := range []string{"", filepath.Join(dir, "missing.json"), corrupt, old} {
		if _, _, ok := LoadCache(path).Projects("org"); ok {
			t.Errorf("LoadCache(%q) returned data", path)
		}
	}
	if err := UpdateCache("", func(*Cache) { t.Fatal("disabled cache was updated") }); err != nil {
		t.Fatal(err)
	}
}

func TestCacheFreshnessAndAge(t *testing.T) {
	now := time.Now()
	if !isFresh(now.Add(-time.Hour), now) || isFresh(now.Add(-CacheMaxAge), now) || isFresh(time.Time{}, now) {
		t.Fatal("isFresh boundaries are wrong")
	}
	for d, want := range map[time.Duration]string{10 * time.Second: "just now", time.Minute: "1 minute ago", 5 * time.Hour: "5 hours ago", 72 * time.Hour: "3 days ago"} {
		if got := cacheAge(now.Add(-d), now); got != want {
			t.Errorf("cacheAge(%v) = %q, want %q", d, got, want)
		}
	}
}

func catalogServer(t *testing.T, repoStatus int) *Client {
	return testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_apis/projects"):
			fmt.Fprint(w, `{"value":[{"id":"1","name":"project"}]}`)
		case strings.HasSuffix(r.URL.Path, "/build/definitions"):
			fmt.Fprint(w, `{"value":[{"id":1,"name":"orders","repository":{"id":"orders","name":"Orders"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/git/repositories"):
			w.WriteHeader(repoStatus)
			fmt.Fprint(w, `{"value":[{"id":"orders","name":"Orders"}]}`)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	})
}

func TestFetchToCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	r, err := catalogServer(t, http.StatusOK).FetchToCache(context.Background(), path, true)
	if err != nil || r.Projects != 1 || r.Pipelines != 1 || r.Repositories != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	c := LoadCache(path)
	if _, _, ok := c.Projects("org"); !ok {
		t.Fatal("projects not cached")
	}
	if _, _, ok := c.Catalog("org", "project"); !ok {
		t.Fatal("catalog not cached")
	}
}

func TestFetchToCacheSkipsPartialCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	r, err := catalogServer(t, http.StatusForbidden).FetchToCache(context.Background(), path, false)
	if err != nil || r.Notice == "" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, _, ok := LoadCache(path).Catalog("org", "project"); ok {
		t.Fatal("partial catalog was cached")
	}
}

func TestTUIShowsFreshCacheWithoutFetching(t *testing.T) {
	u, _ := simulationUI(t)
	u.cachePath = filepath.Join(t.TempDir(), "cache.json")
	if err := UpdateCache(u.cachePath, func(c *Cache) {
		c.SetProjects("example", []Project{{Name: "services"}, {Name: "web"}}, time.Now())
		c.SetCatalog("example", "services", PipelineCatalog{Pipelines: []Pipeline{{Id: 7, Name: "orders"}}, Repositories: []Repo{{Id: "r", Name: "Orders"}}}, time.Now().Add(-2*time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	u.connect()
	if u.busy {
		t.Fatal("a fresh cache still started a fetch")
	}
	if len(u.pipelines) != 1 || u.pipelineTable.GetCell(1, 2).Text != "orders" {
		t.Fatalf("cached pipelines not shown: %+v", u.pipelines)
	}
	if u.projectTable.GetRowCount() != 3 {
		t.Fatalf("cached projects not shown: %d rows", u.projectTable.GetRowCount())
	}
	if status := u.footer.GetText(true); !strings.Contains(status, "fetched 2 hours ago") {
		t.Fatalf("status = %q", status)
	}
}

func TestTUITreatsOldCacheAsStale(t *testing.T) {
	u, _ := simulationUI(t)
	u.cachePath = filepath.Join(t.TempDir(), "cache.json")
	if err := UpdateCache(u.cachePath, func(c *Cache) {
		c.SetCatalog("example", "services", PipelineCatalog{Pipelines: []Pipeline{{Id: 7, Name: "orders"}}}, time.Now().Add(-CacheMaxAge-time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	// connect would start a real fetch here, so check the decision directly.
	if u.useCachedCatalog() {
		t.Fatal("a stale cache was treated as fresh")
	}
	if len(u.pipelines) != 1 {
		t.Fatal("stale cached pipelines were not shown while fetching")
	}
}
