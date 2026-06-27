package workers

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zhxiaom5/aicam/internal/db"
	"github.com/fsnotify/fsnotify"
)

type WatchStatus struct {
	Running      bool     `json:"running"`
	WatchedRoots int      `json:"watched_roots"`
	WatchedPaths []string `json:"watched_paths"`
	RecentEvents []string `json:"recent_events"`
	LastError    string   `json:"last_error"`
}

type RootWatcher struct {
	db         *db.Database
	scanner    *Scanner
	extensions map[string]bool
	watcher    *fsnotify.Watcher
	stopCh     chan struct{}

	mu           sync.Mutex
	running      bool
	rootPaths    map[string]bool
	watchedPaths map[string]bool
	recentEvents []string
	lastError    string
}

func NewRootWatcher(database *db.Database, scanner *Scanner, exts []string) (*RootWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	extMap := map[string]bool{}
	for _, ext := range exts {
		extMap[strings.ToLower(ext)] = true
	}
	return &RootWatcher{
		db:           database,
		scanner:      scanner,
		extensions:   extMap,
		watcher:      w,
		stopCh:       make(chan struct{}),
		rootPaths:    map[string]bool{},
		watchedPaths: map[string]bool{},
		recentEvents: []string{},
	}, nil
}

func (rw *RootWatcher) Start() error {
	rw.mu.Lock()
	if rw.running {
		rw.mu.Unlock()
		return nil
	}
	rw.running = true
	rw.mu.Unlock()

	roots, err := rw.db.ListVideoRoots()
	if err != nil {
		return err
	}
	for _, root := range roots {
		if !root.Enabled || !root.WatchEnabled {
			continue
		}
		if err := rw.addRootAndCameraDirs(root.Path); err != nil {
			rw.setError(err.Error())
		}
	}

	go rw.loop()
	return nil
}

func (rw *RootWatcher) Stop() error {
	rw.mu.Lock()
	if !rw.running {
		rw.mu.Unlock()
		return nil
	}
	rw.running = false
	close(rw.stopCh)
	rw.mu.Unlock()
	return rw.watcher.Close()
}

func (rw *RootWatcher) Status() WatchStatus {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	paths := make([]string, 0, len(rw.watchedPaths))
	for path := range rw.watchedPaths {
		paths = append(paths, path)
	}
	events := append([]string(nil), rw.recentEvents...)
	return WatchStatus{
		Running:      rw.running,
		WatchedRoots: len(paths),
		WatchedPaths: paths,
		RecentEvents: events,
		LastError:    rw.lastError,
	}
}

func (rw *RootWatcher) loop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case event, ok := <-rw.watcher.Events:
			if !ok {
				return
			}
			rw.recordEvent(event.String())
			if event.Op&fsnotify.Create == fsnotify.Create {
				info, err := os.Stat(event.Name)
				if err == nil && info.IsDir() {
					rw.addCreatedDir(event.Name)
					go func(dir string) {
						time.Sleep(300 * time.Millisecond)
						_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
							if walkErr != nil || d.IsDir() {
								return nil
							}
							go rw.tryIndexWhenStable(path)
							return nil
						})
					}(event.Name)
					continue
				}
			}
			if event.Op&(fsnotify.Create|fsnotify.Write) != 0 {
				go rw.tryIndexWhenStable(event.Name)
			}
		case err, ok := <-rw.watcher.Errors:
			if !ok {
				return
			}
			rw.setError(err.Error())
		case <-ticker.C:
			rw.scanEnabledRoots()
		case <-rw.stopCh:
			return
		}
	}
}

func (rw *RootWatcher) addRootAndCameraDirs(root string) error {
	if err := rw.addWatchPath(root); err != nil {
		return err
	}
	rw.mu.Lock()
	rw.rootPaths[root] = true
	rw.mu.Unlock()

	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || shouldSkipSystemDir(entry.Name()) {
			continue
		}
		_ = rw.addWatchPath(filepath.Join(root, entry.Name()))
	}
	return nil
}

func (rw *RootWatcher) addCreatedDir(path string) {
	parent := filepath.Dir(path)
	rw.mu.Lock()
	isRootDir := rw.rootPaths[parent]
	rw.mu.Unlock()
	if isRootDir && !shouldSkipSystemDir(filepath.Base(path)) {
		_ = rw.addWatchPath(path)
	}
}

func (rw *RootWatcher) addWatchPath(path string) error {
	rw.mu.Lock()
	already := rw.watchedPaths[path]
	rw.mu.Unlock()
	if already {
		return nil
	}
	if err := rw.watcher.Add(path); err != nil {
		return err
	}
	rw.mu.Lock()
	rw.watchedPaths[path] = true
	rw.mu.Unlock()
	return nil
}

func (rw *RootWatcher) tryIndexWhenStable(path string) {
	ext := strings.ToLower(filepath.Ext(path))
	if !rw.extensions[ext] {
		return
	}

	var sizeA int64 = -1
	for range 2 {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return
		}
		if sizeA == info.Size() {
			roots, err := rw.db.ListVideoRoots()
			if err != nil {
				rw.setError(err.Error())
				return
			}
			for _, root := range roots {
				if strings.HasPrefix(path, root.Path+string(os.PathSeparator)) || path == root.Path {
					if err := rw.scanner.IndexFile(root, path); err != nil {
						rw.setError(err.Error())
					}
					return
				}
			}
			return
		}
		sizeA = info.Size()
		time.Sleep(200 * time.Millisecond)
	}
}

func (rw *RootWatcher) setError(msg string) {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	rw.lastError = msg
}

func (rw *RootWatcher) recordEvent(msg string) {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	rw.recentEvents = append([]string{msg}, rw.recentEvents...)
	if len(rw.recentEvents) > 10 {
		rw.recentEvents = rw.recentEvents[:10]
	}
}

func (rw *RootWatcher) scanEnabledRoots() {
	roots, err := rw.db.ListVideoRoots()
	if err != nil {
		rw.setError(err.Error())
		return
	}
	rootIDs := make([]int, 0, len(roots))
	for _, root := range roots {
		if root.Enabled && root.WatchEnabled {
			rootIDs = append(rootIDs, root.ID)
		}
	}
	if len(rootIDs) == 0 {
		return
	}
	rw.scanner.ScanWithRequest(ScanRequest{RootIDs: rootIDs, Mode: "watch"})
}
