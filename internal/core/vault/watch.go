package vault

import (
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	fileEventDebounce = 40 * time.Millisecond
	treeEventDebounce = 150 * time.Millisecond
	// Guard against exhausting inotify watches / kqueue file descriptors when a
	// user links a huge directory tree.
	maxWatchedDirs = 4096
)

// FileWatchTarget identifies a single open file to monitor for external edits.
type FileWatchTarget struct {
	RelPath  string
	FullPath string
}

type watchEntry struct {
	relPath  string
	fullPath string
	key      string // normalized path key for event matching
	dir      string // parent directory registered with fsnotify
	size     int64
	modTime  int64
	hash     [32]byte
	hasHash  bool
	missing  bool
}

// FileWatcher uses OS-level fsnotify events to monitor both open editor files
// (for instant content reloads) and vault/source directories (for instant tree
// refreshes) with zero polling overhead.
type FileWatcher struct {
	fsw          *fsnotify.Watcher
	onChange     func(relPath string, deleted bool)
	onTreeChange func()

	mu          sync.Mutex
	entries     map[string]*watchEntry // relPath -> entry
	byKey       map[string]*watchEntry // normalized fullPath -> entry
	treeDirs    map[string]string      // normalized dir key -> clean path
	watchedDirs map[string]string      // normalized dir key -> clean path registered with fsw
	fileTimers  map[string]*time.Timer // relPath -> debounce timer
	treeTimer   *time.Timer
	capWarned   bool
	closed      bool
	wg          sync.WaitGroup
}

// NewFileWatcher creates and starts an fsnotify-backed FileWatcher.
// onChange fires when a watched open file's content changes or is deleted.
// onTreeChange fires (debounced) when files/folders are created, removed, or
// renamed under any directory registered via SetTreeRoots.
func NewFileWatcher(onChange func(relPath string, deleted bool), onTreeChange func()) (*FileWatcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &FileWatcher{
		fsw:          fsw,
		onChange:     onChange,
		onTreeChange: onTreeChange,
		entries:      make(map[string]*watchEntry),
		byKey:        make(map[string]*watchEntry),
		treeDirs:     make(map[string]string),
		watchedDirs:  make(map[string]string),
		fileTimers:   make(map[string]*time.Timer),
	}
	w.wg.Add(1)
	go w.loop()
	return w, nil
}

// SetTargets replaces the set of open files monitored for external edits.
// Already-watched paths keep their baseline snapshot so edits occurring during
// tab switches are not missed.
func (w *FileWatcher) SetTargets(targets []FileWatchTarget) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	nextEntries := make(map[string]*watchEntry, len(targets))
	nextByKey := make(map[string]*watchEntry, len(targets))
	for _, t := range targets {
		if t.RelPath == "" || t.FullPath == "" {
			continue
		}
		cleanFull := filepath.Clean(t.FullPath)
		key := normWatchKey(cleanFull)
		if prev, ok := w.entries[t.RelPath]; ok && prev.key == key {
			nextEntries[t.RelPath] = prev
			nextByKey[key] = prev
			continue
		}
		snap := snapshotPath(t.RelPath, cleanFull, key)
		nextEntries[t.RelPath] = snap
		nextByKey[key] = snap
	}
	// Cancel timers for targets no longer open.
	for rel, timer := range w.fileTimers {
		if _, keep := nextEntries[rel]; !keep {
			timer.Stop()
			delete(w.fileTimers, rel)
		}
	}
	w.entries = nextEntries
	w.byKey = nextByKey
	w.reconcileDirsLocked()
	w.mu.Unlock()
}

// SetTreeRoots replaces the root directories watched for structural changes
// (create, remove, rename). Ignored directories (e.g. .git, node_modules,
// .bugvault) are skipped automatically.
func (w *FileWatcher) SetTreeRoots(roots []string) {
	nextDirs := make(map[string]string)
	hitCap := false
	for i, r := range roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		clean := filepath.Clean(r)
		info, err := os.Stat(clean)
		if err != nil || !info.IsDir() {
			continue
		}
		// Active vault (roots[0]) is watched to full depth; linked source roots
		// match BuildSourceTrees's maxSourceDepth so huge repos cannot starve
		// the watch cap.
		maxDepth := -1
		if i > 0 {
			maxDepth = maxSourceDepth
		}
		if collectWatchDirs(clean, nextDirs, maxWatchedDirs, maxDepth) {
			hitCap = true
		}
	}

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.treeDirs = nextDirs
	if hitCap && !w.capWarned {
		w.capWarned = true
		slog.Warn("file watcher directory cap reached; skipping remaining subdirectories", "maxDirs", maxWatchedDirs)
	}
	w.reconcileDirsLocked()
	w.mu.Unlock()
}

// MarkWrittenContent updates the baseline snapshot for relPath using the
// already-in-memory content string so in-app saves avoid a redundant disk read
// and do not emit a spurious external-change event.
func (w *FileWatcher) MarkWrittenContent(relPath, content string) {
	w.mu.Lock()
	entry, ok := w.entries[relPath]
	if !ok {
		w.mu.Unlock()
		return
	}
	fullPath := entry.fullPath
	key := entry.key
	w.mu.Unlock()

	hash := sha256.Sum256([]byte(content))
	info, err := os.Stat(fullPath)
	expectedSize := int64(len(content))

	w.mu.Lock()
	cur, exists := w.entries[relPath]
	if exists && cur.key == key && err == nil && info.Size() == expectedSize {
		cur.hash = hash
		cur.hasHash = true
		cur.size = info.Size()
		cur.modTime = info.ModTime().UnixNano()
		cur.missing = false
	}
	if timer, has := w.fileTimers[relPath]; has {
		timer.Stop()
		delete(w.fileTimers, relPath)
	}
	w.mu.Unlock()
}

// Clear removes all watched open files.
func (w *FileWatcher) Clear() {
	w.SetTargets(nil)
}

// Stop closes the underlying fsnotify watcher, cancels pending timers, and waits
// for the event goroutine to exit.
func (w *FileWatcher) Stop() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	for rel, timer := range w.fileTimers {
		timer.Stop()
		delete(w.fileTimers, rel)
	}
	if w.treeTimer != nil {
		w.treeTimer.Stop()
		w.treeTimer = nil
	}
	w.mu.Unlock()

	_ = w.fsw.Close()
	w.wg.Wait()
}

func (w *FileWatcher) reconcileDirsLocked() {
	desired := make(map[string]string, len(w.treeDirs)+len(w.entries))
	for key, clean := range w.treeDirs {
		desired[key] = clean
	}
	for _, entry := range w.entries {
		if entry.dir != "" {
			desired[normWatchKey(entry.dir)] = entry.dir
		}
	}

	for key, clean := range w.watchedDirs {
		if _, keep := desired[key]; !keep {
			_ = w.fsw.Remove(clean)
			delete(w.watchedDirs, key)
		}
	}
	for key, clean := range desired {
		if _, exists := w.watchedDirs[key]; !exists {
			if err := w.fsw.Add(clean); err != nil {
				slog.Warn("file watcher add failed", "path", clean, "err", err)
				continue
			}
			w.watchedDirs[key] = clean
		}
	}
}

func (w *FileWatcher) loop() {
	defer w.wg.Done()
	for {
		select {
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			w.handleEvent(ev)
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			if err != nil {
				slog.Warn("file watcher error", "err", err)
			}
		}
	}
}

func (w *FileWatcher) handleEvent(ev fsnotify.Event) {
	if ev.Name == "" {
		return
	}
	cleanPath := filepath.Clean(ev.Name)
	baseName := filepath.Base(cleanPath)
	isTempFile := strings.HasPrefix(baseName, ".bv-tmp-")
	key := normWatchKey(cleanPath)
	isStruct := !isTempFile && (ev.Has(fsnotify.Create) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename))
	isContent := !isTempFile && (ev.Has(fsnotify.Write) || isStruct)

	var (
		matchedRel   string
		triggerTree  bool
		scanNewDir   bool
		parentKey    string
		remainingCap int
	)

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}

	if isContent {
		if entry, ok := w.byKey[key]; ok {
			matchedRel = entry.relPath
		}
	}

	// Clean up stale directory watch entries when a watched folder is deleted
	// or renamed away so recreating the same folder path re-registers it.
	if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
		if _, isDir := w.treeDirs[key]; isDir {
			prefix := key + string(os.PathSeparator)
			for dk, clean := range w.treeDirs {
				if dk == key || strings.HasPrefix(dk, prefix) {
					delete(w.treeDirs, dk)
					if _, ok := w.watchedDirs[dk]; ok {
						_ = w.fsw.Remove(clean)
						delete(w.watchedDirs, dk)
					}
				}
			}
		}
	}

	if isStruct && len(w.treeDirs) > 0 {
		parentKey = normWatchKey(filepath.Dir(cleanPath))
		if _, watched := w.treeDirs[parentKey]; watched {
			triggerTree = true
			if ev.Has(fsnotify.Create) {
				scanNewDir = true
				remainingCap = maxWatchedDirs - len(w.treeDirs)
			}
		}
	}

	if matchedRel != "" {
		w.scheduleFileCheckLocked(matchedRel)
	}
	w.mu.Unlock()

	// Perform filesystem stat/WalkDir outside w.mu so active writes and RPCs
	// are never blocked on large directory creations (e.g. git checkout/unzip).
	if scanNewDir {
		info, err := os.Stat(cleanPath)
		if err == nil && info.IsDir() {
			if isIgnoredDirName(info.Name()) {
				return
			}
			added := make(map[string]string)
			hitCap := collectWatchDirs(cleanPath, added, remainingCap, -1)
			w.mu.Lock()
			if w.closed {
				w.mu.Unlock()
				return
			}
			if _, stillWatched := w.treeDirs[parentKey]; stillWatched {
				if hitCap && !w.capWarned {
					w.capWarned = true
					slog.Warn("file watcher directory cap reached; skipping remaining subdirectories", "maxDirs", maxWatchedDirs)
				}
				for dk, clean := range added {
					if _, exists := w.treeDirs[dk]; !exists {
						w.treeDirs[dk] = clean
						if _, reg := w.watchedDirs[dk]; !reg {
							if err := w.fsw.Add(clean); err != nil {
								slog.Warn("file watcher add failed", "path", clean, "err", err)
								continue
							}
							w.watchedDirs[dk] = clean
						}
					}
				}
				w.scheduleTreeChangeLocked()
			}
			w.mu.Unlock()
			return
		}
	}

	if triggerTree {
		w.mu.Lock()
		if !w.closed {
			w.scheduleTreeChangeLocked()
		}
		w.mu.Unlock()
	}
}

func (w *FileWatcher) scheduleFileCheckLocked(relPath string) {
	if prev, ok := w.fileTimers[relPath]; ok {
		prev.Stop()
	}
	w.fileTimers[relPath] = time.AfterFunc(fileEventDebounce, func() {
		w.checkFile(relPath)
	})
}

func (w *FileWatcher) scheduleTreeChangeLocked() {
	if w.treeTimer != nil {
		w.treeTimer.Stop()
	}
	w.treeTimer = time.AfterFunc(treeEventDebounce, func() {
		w.mu.Lock()
		if w.closed {
			w.mu.Unlock()
			return
		}
		cb := w.onTreeChange
		w.treeTimer = nil
		w.mu.Unlock()
		if cb != nil {
			cb()
		}
	})
}

func (w *FileWatcher) checkFile(relPath string) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	delete(w.fileTimers, relPath)
	entry, ok := w.entries[relPath]
	if !ok {
		w.mu.Unlock()
		return
	}
	prev := *entry
	w.mu.Unlock()

	info, err := os.Stat(prev.fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !prev.missing {
			w.mu.Lock()
			if w.closed {
				w.mu.Unlock()
				return
			}
			cur, exists := w.entries[relPath]
			if !exists || cur.key != prev.key {
				w.mu.Unlock()
				return
			}
			cur.missing = true
			cur.hasHash = false
			cb := w.onChange
			w.mu.Unlock()
			if cb != nil {
				cb(relPath, true)
			}
		}
		return
	}
	if info.IsDir() {
		return
	}

	size := info.Size()
	modTime := info.ModTime().UnixNano()
	if !prev.missing && prev.size == size && prev.modTime == modTime {
		return
	}

	hash, hasHash := computeFileHash(prev.fullPath, size)
	if !prev.missing && prev.hasHash && hasHash && prev.hash == hash {
		w.mu.Lock()
		if cur, exists := w.entries[relPath]; exists && cur.key == prev.key {
			cur.size = size
			cur.modTime = modTime
			cur.hash = hash
			cur.hasHash = hasHash
		}
		w.mu.Unlock()
		return
	}

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	cur, exists := w.entries[relPath]
	if !exists || cur.key != prev.key {
		w.mu.Unlock()
		return
	}
	// Guard against a concurrent MarkWrittenContent that already recorded this exact content.
	if !cur.missing && cur.hasHash && hasHash && cur.hash == hash {
		cur.size = size
		cur.modTime = modTime
		w.mu.Unlock()
		return
	}
	cur.size = size
	cur.modTime = modTime
	cur.hash = hash
	cur.hasHash = hasHash
	cur.missing = false
	cb := w.onChange
	w.mu.Unlock()

	if cb != nil {
		cb(relPath, false)
	}
}

// collectWatchDirs walks root collecting clean dir paths keyed by normWatchKey,
// skipping ignoredDirNames and stopping once limit entries are collected or
// maxDepth (when >= 0) is exceeded. Returns true if the limit was reached.
func collectWatchDirs(root string, out map[string]string, limit, maxDepth int) bool {
	if limit <= 0 {
		return true
	}
	hitCap := false
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if path != root && isIgnoredDirName(d.Name()) {
			return filepath.SkipDir
		}
		if maxDepth >= 0 && path != root {
			if rel, rErr := filepath.Rel(root, path); rErr == nil {
				depth := strings.Count(filepath.ToSlash(rel), "/") + 1
				if depth >= maxDepth {
					return filepath.SkipDir
				}
			}
		}
		clean := filepath.Clean(path)
		key := normWatchKey(clean)
		if _, exists := out[key]; !exists {
			if len(out) >= limit {
				hitCap = true
				return fs.SkipAll
			}
			out[key] = clean
		}
		return nil
	})
	return hitCap
}

func isIgnoredDirName(name string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return ignoredDirNames[strings.ToLower(name)]
	}
	return ignoredDirNames[name]
}

func normWatchKey(cleanPath string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleanPath)
	}
	return cleanPath
}

func snapshotPath(relPath, cleanFull, key string) *watchEntry {
	e := &watchEntry{
		relPath:  relPath,
		fullPath: cleanFull,
		key:      key,
		dir:      filepath.Dir(cleanFull),
	}
	info, err := os.Stat(cleanFull)
	if err != nil {
		e.missing = errors.Is(err, os.ErrNotExist)
		return e
	}
	if info.IsDir() {
		return e
	}
	e.size = info.Size()
	e.modTime = info.ModTime().UnixNano()
	e.hash, e.hasHash = computeFileHash(cleanFull, e.size)
	return e
}

func computeFileHash(fullPath string, size int64) ([32]byte, bool) {
	var zero [32]byte
	if size > maxImageBytes {
		return zero, false
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return zero, false
	}
	defer f.Close() //nolint:errcheck // read-only hash
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return zero, false
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, true
}
