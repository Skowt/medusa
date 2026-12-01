package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"text/tabwriter"

	"github.com/Skowt/medusa/internal/data"
)

func projectCommand() *command {
	return &command{
		name:     "project",
		summary:  "List the repos you work in",
		usage:    "medusa project <command> [flags]",
		long:     "A project is a git repo that workspaces are made from.",
		children: []*command{projectListCommand()},
	}
}

func projectListCommand() *command {
	return &command{
		name:    "list",
		summary: "List the repos medusa knows about",
		usage:   "medusa project list [flags]",
		long: "Lists every repo a workspace has been made from, plus the repos recently\n" +
			"picked in the New Workspace dialog. WORKSPACES counts the workspaces made\n" +
			"from it. Repos whose directory has gone are left out.",
		examples: []string{
			"medusa project list",
			"medusa project list --json | jq -r '.[].path'",
		},
		bind: bindProjectListFlags,
	}
}

type projectListFlags struct {
	asJSON bool
}

func bindProjectListFlags(fs *flag.FlagSet) func(c *cliContext, args []string) error {
	f := &projectListFlags{}
	fs.BoolVar(&f.asJSON, "json", false, "print the result as JSON")
	return func(c *cliContext, args []string) error {
		return runProjectList(c, f, args)
	}
}

type projectEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Workspaces int    `json:"workspaces"`
}

func runProjectList(c *cliContext, f *projectListFlags, args []string) error {
	if len(args) > 0 {
		return usagef("unexpected argument %q", args[0])
	}
	env, err := loadWorkspaceEnv()
	if err != nil {
		return err
	}

	byPath := map[string]*projectEntry{}
	add := func(repo data.RepoRef, counts bool) {
		if repo.Path == "" {
			return
		}
		key := data.NormalizePath(repo.Path)
		entry, ok := byPath[key]
		if !ok {
			name := repo.Name
			if name == "" {
				name = key
			}
			entry = &projectEntry{Name: name, Path: repo.Path}
			byPath[key] = entry
		}
		if counts {
			entry.Workspaces++
		}
	}

	entries, err := env.deps.Registry.ListWorkspaces()
	if err != nil {
		return fmt.Errorf("reading the registry: %w", err)
	}
	for _, e := range entries {
		ws, err := env.deps.Store.Load(data.WorkspaceID(e.ID))
		if err != nil {
			continue
		}
		for _, repo := range ws.Repos {
			add(repo, true)
		}
	}
	if recents, err := env.deps.Recents.List(); err == nil {
		for _, recent := range recents {
			for _, repo := range recent.Repos {
				add(repo, false)
			}
		}
	}

	list := []projectEntry{}
	for _, entry := range byPath {
		if _, err := os.Stat(entry.Path); err != nil {
			continue
		}
		list = append(list, *entry)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name != list[j].Name {
			return list[i].Name < list[j].Name
		}
		return list[i].Path < list[j].Path
	})

	if f.asJSON {
		return printJSON(c.stdout, list)
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tWORKSPACES\tPATH")
	for _, entry := range list {
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%s\n", entry.Name, entry.Workspaces, entry.Path)
	}
	return tw.Flush()
}
