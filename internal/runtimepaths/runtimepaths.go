package runtimepaths

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type StoragePlan struct {
	IsWorktree           bool
	CanonicalRoot        string
	ResolvedDBPath       string
	ResolvedThumbnailDir string
	ResolvedSnapshotDir  string
	CanonicalDBPath      string
	InitializedFrom      string
}

func BuildStoragePlan(cwd string, dbPath string, thumbnailDir string, snapshotDir string) (StoragePlan, error) {
	plan := StoragePlan{
		ResolvedDBPath:       resolvePath(cwd, dbPath),
		ResolvedThumbnailDir: resolvePath(cwd, thumbnailDir),
		ResolvedSnapshotDir:  resolvePath(cwd, snapshotDir),
	}

	canonicalRoot, isWorktree, err := findCanonicalRoot(cwd)
	if err != nil {
		return StoragePlan{}, err
	}
	plan.IsWorktree = isWorktree
	plan.CanonicalRoot = canonicalRoot
	if canonicalRoot != "" {
		plan.CanonicalDBPath = resolvePath(canonicalRoot, dbPath)
	}
	return plan, nil
}

func resolvePath(base string, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(base, path))
}

func findCanonicalRoot(cwd string) (string, bool, error) {
	gitPath := filepath.Join(cwd, ".git")
	info, err := os.Stat(gitPath)
	if err != nil {
		if os.IsNotExist(err) {
			return filepath.Clean(cwd), false, nil
		}
		return "", false, fmt.Errorf("stat .git: %w", err)
	}
	if info.IsDir() {
		return filepath.Clean(cwd), false, nil
	}

	f, err := os.Open(gitPath)
	if err != nil {
		return "", false, fmt.Errorf("open .git: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", false, fmt.Errorf("read .git: %w", err)
		}
		return filepath.Clean(cwd), false, nil
	}
	line := strings.TrimSpace(scanner.Text())
	const prefix = "gitdir:"
	if !strings.HasPrefix(line, prefix) {
		return filepath.Clean(cwd), false, nil
	}
	gitDir := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(cwd, gitDir)
	}
	gitDir = filepath.Clean(gitDir)

	worktreesMarker := string(filepath.Separator) + ".git" + string(filepath.Separator) + "worktrees" + string(filepath.Separator)
	idx := strings.Index(gitDir, worktreesMarker)
	if idx < 0 {
		return filepath.Clean(cwd), false, nil
	}
	return filepath.Clean(gitDir[:idx]), true, nil
}
