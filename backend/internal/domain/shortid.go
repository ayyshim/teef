package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

const shortIDAlphabet = "0123456789abcdefghijklmnopqrstuvwxyz"

// DeriveShortID computes a deterministic 4-character lowercase base36 short ID from entityID,
// avoiding collisions against any ID already in used, and records the result in used.
func DeriveShortID(entityID string, used map[string]bool) string {
	seed := strings.TrimSpace(entityID)
	if seed == "" {
		seed = "entity"
	}
	for salt := 0; ; salt++ {
		input := seed
		if salt > 0 {
			input = fmt.Sprintf("%s#%d", seed, salt)
		}
		sum := sha256.Sum256([]byte(input))
		v := binary.BigEndian.Uint32(sum[:4])
		var buf [4]byte
		for i := 3; i >= 0; i-- {
			buf[i] = shortIDAlphabet[v%36]
			v /= 36
		}
		cand := string(buf[:])
		if used == nil || !used[cand] {
			if used != nil {
				used[cand] = true
			}
			return cand
		}
	}
}

func needsShortID(nodeType string) bool {
	switch nodeType {
	case "goal", "agent", "sticky", "memory", "diff", "attachment":
		return true
	default:
		return false
	}
}

// AssignShortIDs ensures every goal, task, note (sticky/memory/entry), output, and attachment on the board
// has a stable, unique short ID. Existing non-empty ShortIDs are preserved.
func (b *Board) AssignShortIDs() {
	used := make(map[string]bool)
	attShort := make(map[string]string, len(b.Attachments))

	// First pass: register existing short IDs so nothing ever drifts.
	for _, a := range b.Attachments {
		if a.ShortID != "" {
			used[strings.ToLower(a.ShortID)] = true
			attShort[a.ID] = a.ShortID
		}
	}
	for _, n := range b.Nodes {
		if n.ShortID != "" {
			used[strings.ToLower(n.ShortID)] = true
			if n.Type == "attachment" && n.AttachmentID != "" && attShort[n.AttachmentID] == "" {
				attShort[n.AttachmentID] = n.ShortID
			}
		}
		for _, e := range n.Entries {
			if e.ShortID != "" {
				used[strings.ToLower(e.ShortID)] = true
			}
		}
	}
	for _, ag := range b.ArchivedGoals {
		if ag.Goal.ShortID != "" {
			used[strings.ToLower(ag.Goal.ShortID)] = true
		}
		for _, t := range ag.Tasks {
			if t.ShortID != "" {
				used[strings.ToLower(t.ShortID)] = true
			}
		}
		for _, o := range ag.Outputs {
			if o.ShortID != "" {
				used[strings.ToLower(o.ShortID)] = true
			}
		}
		for _, a := range ag.Attachments {
			if a.ShortID != "" {
				used[strings.ToLower(a.ShortID)] = true
			}
		}
	}

	// Second pass: assign deterministic short IDs to attachments first so canvas attachment nodes share them.
	for i := range b.Attachments {
		if b.Attachments[i].ShortID == "" {
			if existing := attShort[b.Attachments[i].ID]; existing != "" {
				b.Attachments[i].ShortID = existing
			} else {
				b.Attachments[i].ShortID = DeriveShortID("att:"+b.Attachments[i].ID, used)
				attShort[b.Attachments[i].ID] = b.Attachments[i].ShortID
			}
		}
	}

	for i := range b.Nodes {
		n := &b.Nodes[i]
		if n.Type == "attachment" && n.AttachmentID != "" {
			if sid := attShort[n.AttachmentID]; sid != "" {
				n.ShortID = sid
			}
		}
		if n.ShortID == "" && needsShortID(n.Type) {
			n.ShortID = DeriveShortID(n.Type+":"+n.ID, used)
		}
		for j := range n.Entries {
			if n.Entries[j].ShortID == "" {
				n.Entries[j].ShortID = DeriveShortID("note:"+n.Entries[j].ID, used)
			}
		}
	}

	for i := range b.ArchivedGoals {
		ag := &b.ArchivedGoals[i]
		if ag.Goal.ShortID == "" && ag.Goal.ID != "" {
			ag.Goal.ShortID = DeriveShortID("goal:"+ag.Goal.ID, used)
		}
		for j := range ag.Tasks {
			if ag.Tasks[j].ShortID == "" {
				ag.Tasks[j].ShortID = DeriveShortID("agent:"+ag.Tasks[j].ID, used)
			}
		}
		for j := range ag.Outputs {
			if ag.Outputs[j].ShortID == "" {
				ag.Outputs[j].ShortID = DeriveShortID("diff:"+ag.Outputs[j].ID, used)
			}
		}
		for j := range ag.Attachments {
			if ag.Attachments[j].ShortID == "" {
				ag.Attachments[j].ShortID = DeriveShortID("att:"+ag.Attachments[j].ID, used)
			}
		}
	}
}
