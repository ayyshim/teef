package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var ErrPathOutsideSandbox = errors.New("path is outside allowed shared directories")

// Sandbox enforces strict directory allowlisting with symlink resolution.
type Sandbox struct {
	mu    sync.RWMutex
	roots []string
}

func NewSandbox(allowedDirs []string) (*Sandbox, error) {
	sb := &Sandbox{}
	sb.SetRoots(allowedDirs)
	return sb, nil
}

func (s *Sandbox) SetRoots(allowedDirs []string) {
	roots := make([]string, 0, len(allowedDirs))
	for _, d := range allowedDirs {
		expanded := expandHome(d)
		abs, err := filepath.Abs(expanded)
		if err != nil {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			abs = resolved
		}
		roots = append(roots, filepath.Clean(abs))
	}
	s.mu.Lock()
	s.roots = roots
	s.mu.Unlock()
}

// Roots returns a copy of the canonical allowed shared root directories.
func (s *Sandbox) Roots() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.roots...)
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// Validate canonicalizes targetPath via filepath.EvalSymlinks and rejects any escape outside shared roots.
func (s *Sandbox) Validate(targetPath string) (string, error) {
	s.mu.RLock()
	roots := append([]string(nil), s.roots...)
	s.mu.RUnlock()
	if len(roots) == 0 {
		return "", ErrPathOutsideSandbox
	}
	expanded := expandHome(strings.TrimSpace(targetPath))
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", fmt.Errorf("resolve abs path: %w", err)
	}
	canonical, err := resolveCanonical(abs)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		rel, err := filepath.Rel(root, canonical)
		if err != nil {
			continue
		}
		if rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..") {
			return canonical, nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrPathOutsideSandbox, targetPath)
}

func resolveCanonical(abs string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved), nil
	}
	// If the target leaf doesn't exist yet, resolve its nearest existing ancestor
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(abs), nil
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Clean(filepath.Join(parts...)), nil
		}
	}
}
