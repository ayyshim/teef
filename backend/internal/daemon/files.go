package daemon

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/ayyshim/teef/backend/internal/protocol"
)

var ignoredDirNames = map[string]bool{
	".git":         true,
	"node_modules": true,
	".next":        true,
	".nuxt":        true,
	"dist":         true,
	"build":        true,
	"vendor":       true,
	"target":       true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	".idea":        true,
	".vscode":      true,
	".cache":       true,
}

// ListFiles searches or browses files and directories strictly within the Sandbox roots.
func ListFiles(sb *Sandbox, req protocol.ListFilesReqPayload) protocol.ListFilesResPayload {
	roots := sb.Roots()
	if len(roots) == 0 {
		return protocol.ListFilesResPayload{Entries: []protocol.FileEntry{}}
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 30
	}
	if limit > 80 {
		limit = 80
	}

	rawQuery := strings.TrimSpace(req.Query)
	if rawQuery == "" {
		return listRootOverview(roots, limit)
	}

	// Path-oriented browse mode when query starts with "/" or "~/"
	if strings.HasPrefix(rawQuery, "/") || strings.HasPrefix(rawQuery, "~/") || rawQuery == "~" {
		if res, handled := browsePathQuery(sb, roots, rawQuery, limit); handled {
			return res
		}
	}

	// Fuzzy / substring search across all shared roots
	return searchAcrossRoots(roots, rawQuery, limit)
}

func listRootOverview(roots []string, limit int) protocol.ListFilesResPayload {
	var out []protocol.FileEntry
	for _, root := range roots {
		out = append(out, protocol.FileEntry{
			Path:    root,
			RelPath: filepath.Base(root),
			Name:    filepath.Base(root),
			IsDir:   true,
			Root:    root,
		})
		if len(out) >= limit {
			return protocol.ListFilesResPayload{Entries: out}
		}
	}
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		children := sortDirEntries(root, root, entries, false)
		for _, ch := range children {
			out = append(out, ch)
			if len(out) >= limit {
				return protocol.ListFilesResPayload{Entries: out}
			}
		}
	}
	return protocol.ListFilesResPayload{Entries: out}
}

func browsePathQuery(sb *Sandbox, roots []string, rawQuery string, limit int) (protocol.ListFilesResPayload, bool) {
	expanded := expandHome(rawQuery)
	hasTrailingSlash := strings.HasSuffix(rawQuery, "/") || strings.HasSuffix(rawQuery, string(filepath.Separator))
	cleaned := filepath.Clean(expanded)

	// 1. If query ends with "/" and resolves to an allowed directory, list its immediate children.
	if hasTrailingSlash {
		if validDir, err := sb.Validate(cleaned); err == nil {
			if info, statErr := os.Stat(validDir); statErr == nil && info.IsDir() {
				entries, readErr := os.ReadDir(validDir)
				if readErr != nil {
					return protocol.ListFilesResPayload{Entries: []protocol.FileEntry{}, Error: readErr.Error()}, true
				}
				root := matchingRoot(roots, validDir)
				children := sortDirEntries(root, validDir, entries, false)
				if len(children) > limit {
					children = children[:limit]
				}
				return protocol.ListFilesResPayload{Entries: children}, true
			}
		}
	}

	// 2. If query points to an existing directory inside sandbox (without trailing slash),
	//    include the directory itself plus matching siblings/children.
	var out []protocol.FileEntry
	seen := make(map[string]bool)
	addEntry := func(e protocol.FileEntry) {
		if seen[e.Path] || len(out) >= limit {
			return
		}
		seen[e.Path] = true
		out = append(out, e)
	}

	if validPath, err := sb.Validate(cleaned); err == nil {
		root := matchingRoot(roots, validPath)
		if info, statErr := os.Stat(validPath); statErr == nil {
			addEntry(makeFileEntry(root, validPath, info.IsDir()))
			if info.IsDir() {
				if entries, readErr := os.ReadDir(validPath); readErr == nil {
					for _, ch := range sortDirEntries(root, validPath, entries, false) {
						addEntry(ch)
					}
				}
				return protocol.ListFilesResPayload{Entries: out}, true
			}
		}
		// Match siblings in parent directory starting with / containing the leaf prefix
		parent := filepath.Dir(validPath)
		leafLower := strings.ToLower(filepath.Base(validPath))
		if validParent, pErr := sb.Validate(parent); pErr == nil {
			if entries, readErr := os.ReadDir(validParent); readErr == nil {
				showDot := strings.HasPrefix(leafLower, ".")
				all := sortDirEntries(root, validParent, entries, showDot)
				for _, ch := range all {
					if strings.HasPrefix(strings.ToLower(ch.Name), leafLower) {
						addEntry(ch)
					}
				}
				for _, ch := range all {
					if strings.Contains(strings.ToLower(ch.Name), leafLower) {
						addEntry(ch)
					}
				}
				if len(out) > 0 {
					return protocol.ListFilesResPayload{Entries: out}, true
				}
			}
		}
	}

	// 3. Check if user is typing a leading prefix of any shared root (e.g. "/Users/odin/Work")
	qLower := strings.ToLower(cleaned)
	for _, root := range roots {
		rLower := strings.ToLower(root)
		if strings.HasPrefix(rLower, qLower) || strings.Contains(rLower, qLower) {
			addEntry(protocol.FileEntry{
				Path:    root,
				RelPath: filepath.Base(root),
				Name:    filepath.Base(root),
				IsDir:   true,
				Root:    root,
			})
		}
	}
	if len(out) > 0 {
		return protocol.ListFilesResPayload{Entries: out}, true
	}

	// 4. Otherwise fall back to searching relative paths inside roots (e.g. "/backend/api")
	return searchAcrossRoots(roots, strings.TrimLeft(rawQuery, "/"), limit), true
}

type scoredEntry struct {
	entry protocol.FileEntry
	score int
}

func searchAcrossRoots(roots []string, query string, limit int) protocol.ListFilesResPayload {
	qLower := strings.ToLower(strings.TrimSpace(query))
	terms := strings.FieldsFunc(qLower, func(r rune) bool {
		return r == ' ' || r == '\t'
	})
	if len(terms) == 0 {
		return listRootOverview(roots, limit)
	}

	const (
		maxDepth   = 6
		maxVisited = 4000
	)
	visited := 0
	var matches []scoredEntry

	for _, root := range roots {
		rootBase := filepath.Base(root)
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			visited++
			if visited > maxVisited {
				return fs.SkipAll
			}
			name := d.Name()
			if p != root {
				if d.IsDir() && ignoredDirNames[name] {
					return filepath.SkipDir
				}
				if strings.HasPrefix(name, ".") && !strings.HasPrefix(qLower, ".") && !strings.Contains(qLower, "/.") {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				rel, rErr := filepath.Rel(root, p)
				if rErr == nil && strings.Count(rel, string(filepath.Separator)) >= maxDepth {
					if d.IsDir() {
						return filepath.SkipDir
					}
				}
			}

			entry := makeFileEntry(root, p, d.IsDir())
			haystack := strings.ToLower(entry.Path + " " + rootBase + "/" + entry.RelPath)
			for _, term := range terms {
				if !strings.Contains(haystack, term) {
					return nil
				}
			}
			score := scoreEntry(entry, qLower)
			matches = append(matches, scoredEntry{entry: entry, score: score})
			return nil
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if len(matches[i].entry.RelPath) != len(matches[j].entry.RelPath) {
			return len(matches[i].entry.RelPath) < len(matches[j].entry.RelPath)
		}
		return matches[i].entry.Path < matches[j].entry.Path
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]protocol.FileEntry, 0, len(matches))
	for _, m := range matches {
		out = append(out, m.entry)
	}
	return protocol.ListFilesResPayload{Entries: out}
}

func scoreEntry(e protocol.FileEntry, qLower string) int {
	nameLower := strings.ToLower(e.Name)
	relLower := strings.ToLower(e.RelPath)
	score := 10
	if nameLower == qLower {
		score += 100
	} else if strings.HasPrefix(nameLower, qLower) {
		score += 70
	} else if strings.Contains(nameLower, qLower) {
		score += 45
	} else if strings.HasSuffix(relLower, qLower) {
		score += 35
	} else if strings.Contains(relLower, qLower) {
		score += 20
	}
	if e.IsDir {
		score += 3
	}
	return score
}

func sortDirEntries(root, dir string, entries []os.DirEntry, showHidden bool) []protocol.FileEntry {
	var out []protocol.FileEntry
	for _, de := range entries {
		name := de.Name()
		if ignoredDirNames[name] {
			continue
		}
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		out = append(out, makeFileEntry(root, full, de.IsDir()))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func makeFileEntry(root, fullPath string, isDir bool) protocol.FileEntry {
	rel := filepath.Base(root)
	if r, err := filepath.Rel(root, fullPath); err == nil && r != "." {
		rel = filepath.ToSlash(filepath.Join(filepath.Base(root), r))
	}
	return protocol.FileEntry{
		Path:    filepath.ToSlash(fullPath),
		RelPath: rel,
		Name:    filepath.Base(fullPath),
		IsDir:   isDir,
		Root:    filepath.ToSlash(root),
	}
}

func matchingRoot(roots []string, target string) string {
	for _, r := range roots {
		rel, err := filepath.Rel(r, target)
		if err == nil && (rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")) {
			return r
		}
	}
	if len(roots) > 0 {
		return roots[0]
	}
	return ""
}

// ReadFile safely reads a text file or lists a directory strictly inside Sandbox roots.
func ReadFile(sb *Sandbox, req protocol.ReadFileReqPayload) protocol.ReadFileResPayload {
	target := strings.TrimSpace(req.Path)
	if target == "" {
		return protocol.ReadFileResPayload{Error: "path is required"}
	}
	canonical, err := sb.Validate(target)
	if err != nil {
		return protocol.ReadFileResPayload{
			Path:  target,
			Error: fmt.Sprintf("%v — run `teefd share <path>` on this device to allow access", err),
		}
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return protocol.ReadFileResPayload{Path: filepath.ToSlash(canonical), Error: err.Error()}
	}
	if info.IsDir() {
		entries, readErr := os.ReadDir(canonical)
		if readErr != nil {
			return protocol.ReadFileResPayload{Path: filepath.ToSlash(canonical), IsDir: true, Error: readErr.Error()}
		}
		root := matchingRoot(sb.Roots(), canonical)
		sorted := sortDirEntries(root, canonical, entries, false)
		var lines []string
		for i, e := range sorted {
			if i >= 50 {
				lines = append(lines, fmt.Sprintf("... (%d more entries)", len(sorted)-i))
				break
			}
			suffix := ""
			if e.IsDir {
				suffix = "/"
			}
			lines = append(lines, e.Name+suffix)
		}
		return protocol.ReadFileResPayload{
			Path:    filepath.ToSlash(canonical),
			IsDir:   true,
			Content: strings.Join(lines, "\n"),
			Size:    int64(len(sorted)),
		}
	}

	maxBytes := req.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 64 * 1024
	}
	if maxBytes > 128*1024 {
		maxBytes = 128 * 1024
	}
	f, err := os.Open(canonical)
	if err != nil {
		return protocol.ReadFileResPayload{Path: filepath.ToSlash(canonical), Error: err.Error()}
	}
	defer f.Close()

	buf := make([]byte, maxBytes+1)
	n, readErr := io.ReadFull(f, buf)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return protocol.ReadFileResPayload{Path: filepath.ToSlash(canonical), Error: err.Error()}
	}
	data := buf[:n]
	truncated := len(data) > maxBytes
	if truncated {
		data = trimIncompleteTrailingUTF8(data[:maxBytes])
	}
	if isLikelyBinary(data) {
		return protocol.ReadFileResPayload{
			Path:  filepath.ToSlash(canonical),
			Size:  info.Size(),
			Error: "binary file (cannot preview inline)",
		}
	}
	content := string(data)
	if !utf8.Valid(data) {
		content = strings.ToValidUTF8(content, " ")
	}
	return protocol.ReadFileResPayload{
		Path:      filepath.ToSlash(canonical),
		IsDir:     false,
		Content:   content,
		Truncated: truncated,
		Size:      info.Size(),
	}
}

// trimIncompleteTrailingUTF8 backs off up to 3 bytes if slicing at maxBytes split a multi-byte UTF-8 rune.
func trimIncompleteTrailingUTF8(b []byte) []byte {
	for cut := 0; cut < 4 && len(b) > 0; cut++ {
		if utf8.Valid(b) {
			return b
		}
		last := b[len(b)-1]
		// Only trim bytes that could be part of an incomplete trailing UTF-8 sequence (high bit set).
		if last < 0x80 {
			break
		}
		b = b[:len(b)-1]
		// Stop once we trimmed the UTF-8 leading byte (11xxxxxx)
		if last&0xC0 == 0xC0 {
			break
		}
	}
	return b
}

func isLikelyBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	if bytes.IndexByte(data, 0) != -1 {
		return true
	}
	control := 0
	for _, c := range data {
		if c < 0x20 && c != '\n' && c != '\r' && c != '\t' && c != '\f' {
			control++
		}
	}
	return control*10 > len(data)
}
