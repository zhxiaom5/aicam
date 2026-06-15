package runtimepaths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildStoragePlanForMainWorkspace(t *testing.T) {
	cwd := t.TempDir()
	gitDir := filepath.Join(cwd, ".git")
	if err := os.MkdirAll(gitDir, 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	plan, err := BuildStoragePlan(cwd, "data/db/index.db", "data/thumbnails", "data/snapshots")
	if err != nil {
		t.Fatalf("BuildStoragePlan: %v", err)
	}
	if plan.IsWorktree {
		t.Fatalf("expected main workspace, got worktree")
	}
	if plan.CanonicalRoot != filepath.Clean(cwd) {
		t.Fatalf("expected canonical root %s, got %s", cwd, plan.CanonicalRoot)
	}
	if plan.ResolvedDBPath != filepath.Join(cwd, "data/db/index.db") {
		t.Fatalf("unexpected resolved db path: %s", plan.ResolvedDBPath)
	}
	if plan.CanonicalDBPath != filepath.Join(cwd, "data/db/index.db") {
		t.Fatalf("unexpected canonical db path: %s", plan.CanonicalDBPath)
	}
}

func TestBuildStoragePlanForWorktreeUsesCanonicalRootFromGitdir(t *testing.T) {
	workspace := t.TempDir()
	canonicalRoot := filepath.Join(workspace, "AiCam")
	worktreeRoot := filepath.Join(workspace, ".codex", "worktrees", "c474", "AiCam")
	gitWorktreeDir := filepath.Join(canonicalRoot, ".git", "worktrees", "AiCam")
	if err := os.MkdirAll(gitWorktreeDir, 0755); err != nil {
		t.Fatalf("mkdir git worktree dir: %v", err)
	}
	if err := os.MkdirAll(worktreeRoot, 0755); err != nil {
		t.Fatalf("mkdir worktree root: %v", err)
	}
	gitFile := []byte("gitdir: " + gitWorktreeDir + "\n")
	if err := os.WriteFile(filepath.Join(worktreeRoot, ".git"), gitFile, 0644); err != nil {
		t.Fatalf("write .git file: %v", err)
	}

	plan, err := BuildStoragePlan(worktreeRoot, "data/db/index.db", "data/thumbnails", "data/snapshots")
	if err != nil {
		t.Fatalf("BuildStoragePlan: %v", err)
	}
	if !plan.IsWorktree {
		t.Fatalf("expected worktree plan")
	}
	if plan.CanonicalRoot != filepath.Clean(canonicalRoot) {
		t.Fatalf("expected canonical root %s, got %s", canonicalRoot, plan.CanonicalRoot)
	}
	if plan.ResolvedDBPath != filepath.Join(worktreeRoot, "data/db/index.db") {
		t.Fatalf("unexpected resolved db path: %s", plan.ResolvedDBPath)
	}
	if plan.CanonicalDBPath != filepath.Join(canonicalRoot, "data/db/index.db") {
		t.Fatalf("unexpected canonical db path: %s", plan.CanonicalDBPath)
	}
}
