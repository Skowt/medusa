package main

import (
	"path/filepath"
	"testing"
)

// The Lobby agent finds where to start work with `project list`, so every repo
// a workspace was made from has to be on it, once, however many workspaces it
// has.
func TestProjectListShowsReposWorkspacesWereMadeFrom(t *testing.T) {
	cliHome(t)
	repo := cliRepo(t)
	for _, name := range []string{"one", "two"} {
		if r := cli(t, "", "ws", "new", name, "--repo", repo, "--from-current", "--no-agent"); r.code != 0 {
			t.Fatalf("new %s: code %d\n%s", name, r.code, r.stderr)
		}
	}

	r := cli(t, "", "project", "list", "--json")
	if r.code != 0 {
		t.Fatalf("code %d, stderr:\n%s", r.code, r.stderr)
	}
	got := decode[[]projectEntry](t, r)
	if len(got) != 1 {
		t.Fatalf("got %d projects, want the one repo: %+v", len(got), got)
	}
	if got[0].Path != repo || got[0].Name != filepath.Base(repo) || got[0].Workspaces != 2 {
		t.Fatalf("project = %+v, want %s with 2 workspaces", got[0], repo)
	}
}

func TestProjectListIsEmptyOnAFreshInstall(t *testing.T) {
	cliHome(t)
	r := cli(t, "", "project", "list", "--json")
	if r.code != 0 {
		t.Fatalf("code %d, stderr:\n%s", r.code, r.stderr)
	}
	if got := decode[[]projectEntry](t, r); len(got) != 0 {
		t.Fatalf("fresh install lists projects: %+v", got)
	}
}
