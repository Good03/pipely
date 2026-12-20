package pipely

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// CacheMaxAge is how long cached projects, repositories and pipelines are
// used before the TUI fetches them again on its own. The r key and
// `pipely fetch` always fetch.
const CacheMaxAge = 24 * time.Hour

// Cache holds slow-changing lists fetched from Azure DevOps, so the TUI can
// show them without waiting for the network. It never holds credentials, and
// it never holds run status, timelines, logs or approvals, which change too
// quickly. Deleting the file is always safe.
type Cache struct {
	Version int                  `json:"version"`
	Orgs    map[string]*OrgCache `json:"orgs,omitempty"`
}

// OrgCache is the cached data for one organization.
type OrgCache struct {
	Projects          []Project                 `json:"projects,omitempty"`
	ProjectsFetchedAt time.Time                 `json:"projectsFetchedAt,omitzero"`
	Catalogs          map[string]*CachedCatalog `json:"catalogs,omitempty"`
}

// CachedCatalog is the repository and pipeline list for one project.
type CachedCatalog struct {
	Pipelines    []Pipeline `json:"pipelines"`
	Repositories []Repo     `json:"repositories"`
	FetchedAt    time.Time  `json:"fetchedAt"`
}

const cacheVersion = 1

// GetCachePath returns the default cache file location.
func GetCachePath() string {
	dir, e := os.UserCacheDir()
	if e != nil {
		return filepath.Join(".pipely", "cache.json")
	}
	return filepath.Join(dir, "pipely", "cache.json")
}

// LoadCache reads the cache file. A missing, unreadable or outdated file
// yields an empty cache, because everything in it can be fetched again.
func LoadCache(path string) *Cache {
	empty := &Cache{Version: cacheVersion}
	if path == "" {
		return empty
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return empty
	}
	var c Cache
	if json.Unmarshal(data, &c) != nil || c.Version != cacheVersion {
		return empty
	}
	return &c
}

// UpdateCache reads the current file, applies change and writes it back, so
// a TUI and a CLI command updating different projects do not drop each
// other's entries. An empty path disables the cache.
func UpdateCache(path string, change func(*Cache)) error {
	if path == "" {
		return nil
	}
	c := LoadCache(path)
	change(c)
	c.Version = cacheVersion
	return writeJSONAtomic(path, c)
}

func (c *Cache) org(name string, create bool) *OrgCache {
	if o := c.Orgs[name]; o != nil || !create {
		return o
	}
	if c.Orgs == nil {
		c.Orgs = map[string]*OrgCache{}
	}
	o := &OrgCache{}
	c.Orgs[name] = o
	return o
}

// Projects returns the cached projects of org and when they were fetched.
func (c *Cache) Projects(org string) ([]Project, time.Time, bool) {
	o := c.org(org, false)
	if o == nil || o.ProjectsFetchedAt.IsZero() {
		return nil, time.Time{}, false
	}
	return append([]Project(nil), o.Projects...), o.ProjectsFetchedAt, true
}

// SetProjects stores the projects of org, fetched now.
func (c *Cache) SetProjects(org string, projects []Project, now time.Time) {
	o := c.org(org, true)
	o.Projects = append([]Project(nil), projects...)
	sort.Slice(o.Projects, func(i, j int) bool { return o.Projects[i].Name < o.Projects[j].Name })
	o.ProjectsFetchedAt = now
}

// Catalog returns the cached repositories and pipelines of a project.
func (c *Cache) Catalog(org, project string) (PipelineCatalog, time.Time, bool) {
	o := c.org(org, false)
	if o == nil || o.Catalogs[project] == nil {
		return PipelineCatalog{}, time.Time{}, false
	}
	x := o.Catalogs[project]
	return PipelineCatalog{
		Pipelines:    append([]Pipeline(nil), x.Pipelines...),
		Repositories: append([]Repo(nil), x.Repositories...),
	}, x.FetchedAt, true
}

// SetCatalog stores the repositories and pipelines of a project, fetched now.
// The catalog's notice is a message for the current session and is not kept.
func (c *Cache) SetCatalog(org, project string, catalog PipelineCatalog, now time.Time) {
	o := c.org(org, true)
	if o.Catalogs == nil {
		o.Catalogs = map[string]*CachedCatalog{}
	}
	o.Catalogs[project] = &CachedCatalog{
		Pipelines:    append([]Pipeline(nil), catalog.Pipelines...),
		Repositories: append([]Repo(nil), catalog.Repositories...),
		FetchedAt:    now,
	}
}

// isFresh reports whether data fetched at t is still within CacheMaxAge.
func isFresh(t, now time.Time) bool {
	return !t.IsZero() && now.Sub(t) < CacheMaxAge
}

// cacheAge describes how long ago data was fetched, for status lines.
func cacheAge(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	default:
		return plural(int(d/(24*time.Hour)), "day") + " ago"
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// FetchResult summarises one `pipely fetch` of a project.
type FetchResult struct {
	Org          string `json:"org"`
	Project      string `json:"project"`
	Projects     int    `json:"projects,omitempty"`
	Repositories int    `json:"repositories"`
	Pipelines    int    `json:"pipelines"`
	Notice       string `json:"notice,omitempty"`
}

// FetchToCache downloads the client's project catalog, and the organization's
// project list when includeProjects is set, and stores them in the cache.
func (c *Client) FetchToCache(ctx context.Context, cachePath string, includeProjects bool) (FetchResult, error) {
	result := FetchResult{Org: c.Org, Project: c.Project}
	var projects []Project
	if includeProjects {
		var err error
		if projects, err = c.Projects(ctx); err != nil {
			return result, fmt.Errorf("list projects in %s: %w", c.Org, err)
		}
		result.Projects = len(projects)
	}
	catalog, err := c.Catalog(ctx)
	if err != nil {
		return result, fmt.Errorf("list pipelines in %s/%s: %w", c.Org, c.Project, err)
	}
	result.Repositories, result.Pipelines, result.Notice = len(catalog.Repositories), len(catalog.Pipelines), catalog.Notice
	now := time.Now()
	return result, UpdateCache(cachePath, func(cache *Cache) {
		if includeProjects {
			cache.SetProjects(c.Org, projects, now)
		}
		if catalog.Notice == "" {
			cache.SetCatalog(c.Org, c.Project, catalog, now)
		}
	})
}
