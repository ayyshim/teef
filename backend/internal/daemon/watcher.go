package daemon

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ayyshim/teef/backend/internal/artifacts"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/fsnotify/fsnotify"
)

const maxSnapshotBytes = 256 * 1024

// DirWatcher captures pre-job snapshots and watches real-time edits via fsnotify (Git and non-Git folders).
type DirWatcher struct {
	root      string
	watcher   *fsnotify.Watcher
	mu        sync.Mutex
	snapshots map[string]string // relPath -> content
	onDiff    func(protocol.DiffProducedPayload)
	stopCh    chan struct{}
}

func StartDirWatcher(root string, onDiff func(protocol.DiffProducedPayload)) (*DirWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	dw := &DirWatcher{
		root:      root,
		watcher:   w,
		snapshots: make(map[string]string),
		onDiff:    onDiff,
		stopCh:    make(chan struct{}),
	}

	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" || name == "dist" || name == ".next" {
				return filepath.SkipDir
			}
			_ = w.Add(p)
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxSnapshotBytes {
			return nil
		}
		if raw, err := os.ReadFile(p); err == nil && isLikelyText(raw) {
			if rel, err := filepath.Rel(root, p); err == nil {
				dw.snapshots[filepath.ToSlash(rel)] = string(raw)
			}
		}
		return nil
	})

	go dw.loop()
	return dw, nil
}

func (dw *DirWatcher) loop() {
	for {
		select {
		case <-dw.stopCh:
			return
		case ev, ok := <-dw.watcher.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create) == 0 {
				continue
			}
			info, err := os.Stat(ev.Name)
			if err != nil || info.IsDir() || info.Size() > maxSnapshotBytes {
				continue
			}
			raw, err := os.ReadFile(ev.Name)
			if err != nil || !isLikelyText(raw) {
				continue
			}
			rel, err := filepath.Rel(dw.root, ev.Name)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			relSlash := filepath.ToSlash(rel)

			dw.mu.Lock()
			prev := dw.snapshots[relSlash]
			cur := string(raw)
			if prev == cur {
				dw.mu.Unlock()
				continue
			}
			lines := artifacts.ComputeUnifiedDiff(prev, cur)
			dw.snapshots[relSlash] = cur
			dw.mu.Unlock()

			if len(lines) > 0 && dw.onDiff != nil {
				dw.onDiff(protocol.DiffProducedPayload{
					FilePath:   relSlash,
					Language:   detectLanguage(relSlash),
					Summary:    "Captured live file modification in " + relSlash,
					WorkingDir: dw.root,
					Lines:      lines,
				})
			}
		case _, ok := <-dw.watcher.Errors:
			if !ok {
				return
			}
		}
	}
}

func (dw *DirWatcher) Close() {
	select {
	case <-dw.stopCh:
	default:
		close(dw.stopCh)
	}
	_ = dw.watcher.Close()
}

func isLikelyText(b []byte) bool {
	limit := len(b)
	if limit > 1024 {
		limit = 1024
	}
	for i := 0; i < limit; i++ {
		if b[i] == 0 {
			return false
		}
	}
	return true
}

func detectLanguage(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".md":
		return "markdown"
	case ".fountain":
		return "fountain"
	case ".sql":
		return "sql"
	case ".py":
		return "python"
	case ".json":
		return "json"
	default:
		return "text"
	}
}
