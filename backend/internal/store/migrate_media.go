package store

import "github.com/ayyshim/teef/backend/internal/domain"

// migrateImageNodesToMedia turns legacy "image" nodes into "media" nodes and stamps every media
// node's kind from its file path, which also repairs kinds after the allowlist changes.
// It is idempotent and returns how many nodes changed.
func migrateImageNodesToMedia(snap *domain.WorkspaceSnapshot) int {
	changed := 0
	for bi := range snap.Boards {
		nodes := snap.Boards[bi].Nodes
		for i := range nodes {
			n := &nodes[i]
			dirty := false
			if n.Type == "image" {
				n.Type = "media"
				dirty = true
			}
			if n.Type != "media" {
				continue
			}
			if kind := domain.MediaTypeForPath(n.FilePath).Kind; n.MediaKind != kind {
				n.MediaKind = kind
				dirty = true
			}
			if dirty {
				changed++
			}
		}
	}
	return changed
}
