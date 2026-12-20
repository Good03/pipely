package pipely

import (
	"fmt"
	"time"
)

// useCachedCatalog shows the cached projects, repositories and pipelines for
// the current context. It reports whether the catalog is fresh enough to
// skip fetching it again.
func (u *terminalUI) useCachedCatalog() (fresh bool) {
	if u.cachePath == "" {
		return false
	}
	cache := LoadCache(u.cachePath)
	if projects, _, ok := cache.Projects(u.config.Org); ok {
		u.projects, u.projectsOrg = projects, u.config.Org
	}
	catalog, fetchedAt, ok := cache.Catalog(u.config.Org, u.config.Project)
	if !ok {
		return false
	}
	u.pipelines, u.repositories = catalog.Pipelines, catalog.Repositories
	u.catalogFetchedAt = fetchedAt
	return isFresh(fetchedAt, time.Now())
}

// cacheStatus describes the cached catalog shown on the pipelines screen.
func (u *terminalUI) cacheStatus() string {
	return fmt.Sprintf("%d repositories · %d pipelines · fetched %s · r refresh",
		len(u.repositories), len(u.pipelines), cacheAge(u.catalogFetchedAt, time.Now()))
}

// saveProjectsToCache stores a fresh project list for org.
func (u *terminalUI) saveProjectsToCache(org string, projects []Project) {
	u.writeCache(func(c *Cache) { c.SetProjects(org, projects, time.Now()) })
}

func (u *terminalUI) writeCache(change func(*Cache)) {
	if err := UpdateCache(u.cachePath, change); err != nil {
		// The cache only saves time; keep working and say why it was not saved.
		u.status("Could not save the local cache: " + err.Error())
	}
}
