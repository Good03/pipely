package main

import (
	"fmt"

	p "github.com/Good03/pipely/internal/pipely"
	"github.com/spf13/cobra"
)

var cacheFile string

// cachedCatalog returns the cached catalog for the selected context.
func cachedCatalog() (p.PipelineCatalog, error) {
	c, e := settings()
	if e != nil {
		return p.PipelineCatalog{}, e
	}
	catalog, _, ok := p.LoadCache(cacheFile).Catalog(c.Org, c.Project)
	if !ok {
		return p.PipelineCatalog{}, fmt.Errorf("no cached pipelines for %s/%s; run pipely fetch first", c.Org, c.Project)
	}
	return catalog, nil
}

// cachedProjects returns the cached projects of the selected organization.
func cachedProjects() ([]p.Project, error) {
	c, e := settings()
	if e != nil {
		return nil, e
	}
	projects, _, ok := p.LoadCache(cacheFile).Projects(c.Org)
	if !ok {
		return nil, fmt.Errorf("no cached projects for %s; run pipely fetch first", c.Org)
	}
	return projects, nil
}

func addFetchCommand() {
	var all bool
	fetch := command("fetch", "Download projects, repositories and pipelines into the local cache", cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		c, e := settings()
		if e != nil {
			return e
		}
		if c.Org == "" || c.Project == "" {
			return fmt.Errorf("select an organization and project with pipely context use ORG PROJECT")
		}
		targets := []p.Context{{Org: c.Org, Project: c.Project}}
		if all {
			for _, x := range c.Contexts {
				if x != targets[0] {
					targets = append(targets, x)
				}
			}
		}
		results := []p.FetchResult{}
		var failed error
		orgsDone := map[string]bool{}
		for _, target := range targets {
			next := c
			next.Org, next.Project = target.Org, target.Project
			cl, e := p.NewClient(next)
			if e == nil {
				var r p.FetchResult
				r, e = cl.FetchToCache(cmd.Context(), cacheFile, !orgsDone[target.Org])
				if e == nil {
					orgsDone[target.Org] = true
					results = append(results, r)
					continue
				}
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "%s/%s: %v\n", target.Org, target.Project, e)
			failed = fmt.Errorf("some contexts could not be fetched")
		}
		if asJSON {
			if e := output(cmd, results); e != nil {
				return e
			}
		} else {
			for _, r := range results {
				fmt.Fprintf(cmd.OutOrStdout(), "%s/%s: %d repositories, %d pipelines\n", r.Org, r.Project, r.Repositories, r.Pipelines)
				if r.Notice != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "  %s (not cached)\n", r.Notice)
				}
			}
		}
		return failed
	})
	fetch.Flags().BoolVar(&all, "all", false, "Fetch every saved organization/project context")
	rootCmd.AddCommand(fetch)
}

const cachedFlagHelp = "Read from the local cache (see pipely fetch) instead of calling Azure DevOps"

// cachedOr runs fromCache when *cached is set, otherwise live with a client.
func cachedOr(cached *bool, fromCache func(*cobra.Command) error, live func(*cobra.Command, *p.Client, []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if *cached {
			return fromCache(cmd)
		}
		return withClient(live)(cmd, args)
	}
}
