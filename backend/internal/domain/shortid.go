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

// AssignShortIDs ensures every goal, task, planned task, note (sticky/memory/entry), output, and attachment
// on the board has a stable, unique short ID. Existing non-empty ShortIDs are preserved.
func (b *Board) AssignShortIDs() {
	_ = b.BackfillShortIDs()
}

// BackfillShortIDs assigns deterministic short IDs to every entity on the board missing one
// and returns the number of entities updated.
func (b *Board) BackfillShortIDs() int {
	updated := 0
	used := make(map[string]bool)
	attShort := make(map[string]string, len(b.Attachments))

	// First pass: register existing short IDs so nothing ever drifts.
	if b.ShortID != "" {
		used[strings.ToLower(b.ShortID)] = true
	}
	for _, it := range b.InboxItems {
		if it.ShortID != "" {
			used[strings.ToLower(it.ShortID)] = true
		}
	}
	for _, m := range b.ChatMessages {
		if m.ShortID != "" {
			used[strings.ToLower(m.ShortID)] = true
		}
	}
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
		if n.Plan != nil {
			for _, pt := range n.Plan.Tasks {
				if pt.ShortID != "" {
					used[strings.ToLower(pt.ShortID)] = true
				}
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
		for _, m := range ag.Messages {
			if m.ShortID != "" {
				used[strings.ToLower(m.ShortID)] = true
			}
		}
		for _, a := range ag.Attachments {
			if a.ShortID != "" {
				used[strings.ToLower(a.ShortID)] = true
				if attShort[a.ID] == "" {
					attShort[a.ID] = a.ShortID
				}
			}
		}
	}

	// Second pass: assign deterministic short IDs to attachments first so canvas attachment nodes share them.
	for i := range b.Attachments {
		if b.Attachments[i].WorkspaceID == "" && b.ID != "" {
			b.Attachments[i].WorkspaceID = b.ID
			updated++
		}
		if b.Attachments[i].ShortID == "" {
			if existing := attShort[b.Attachments[i].ID]; existing != "" {
				b.Attachments[i].ShortID = existing
			} else {
				b.Attachments[i].ShortID = DeriveShortID("att:"+b.Attachments[i].ID, used)
				attShort[b.Attachments[i].ID] = b.Attachments[i].ShortID
			}
			updated++
		}
	}

	for i := range b.Nodes {
		n := &b.Nodes[i]
		if n.Type == "attachment" && n.AttachmentID != "" {
			if sid := attShort[n.AttachmentID]; sid != "" && n.ShortID != sid {
				n.ShortID = sid
				updated++
			}
		}
		if n.ShortID == "" && needsShortID(n.Type) {
			n.ShortID = DeriveShortID(n.Type+":"+n.ID, used)
			updated++
		}
		for j := range n.Entries {
			if n.Entries[j].ShortID == "" {
				n.Entries[j].ShortID = DeriveShortID("note:"+n.Entries[j].ID, used)
				updated++
			}
		}
		if n.Plan != nil {
			for j := range n.Plan.Tasks {
				if n.Plan.Tasks[j].ShortID == "" {
					n.Plan.Tasks[j].ShortID = DeriveShortID("plan-task:"+n.Plan.Tasks[j].ID, used)
					updated++
				}
			}
		}
	}

	if b.ShortID == "" && b.ID != "" {
		b.ShortID = DeriveShortID("board:"+b.ID, used)
		updated++
	}
	for i := range b.InboxItems {
		if b.InboxItems[i].ShortID == "" {
			b.InboxItems[i].ShortID = DeriveShortID("inbox:"+b.InboxItems[i].ID, used)
			updated++
		}
	}
	updated += assignMessageShortIDs(b.ChatMessages, used)

	for i := range b.ArchivedGoals {
		ag := &b.ArchivedGoals[i]
		updated += assignMessageShortIDs(ag.Messages, used)
		if ag.Goal.ShortID == "" && ag.Goal.ID != "" {
			ag.Goal.ShortID = DeriveShortID("goal:"+ag.Goal.ID, used)
			updated++
		}
		for j := range ag.Tasks {
			if ag.Tasks[j].ShortID == "" {
				ag.Tasks[j].ShortID = DeriveShortID("agent:"+ag.Tasks[j].ID, used)
				updated++
			}
		}
		for j := range ag.Outputs {
			if ag.Outputs[j].ShortID == "" {
				ag.Outputs[j].ShortID = DeriveShortID("diff:"+ag.Outputs[j].ID, used)
				updated++
			}
		}
		for j := range ag.Attachments {
			if ag.Attachments[j].WorkspaceID == "" && b.ID != "" {
				ag.Attachments[j].WorkspaceID = b.ID
				updated++
			}
			if ag.Attachments[j].ShortID == "" {
				if existing := attShort[ag.Attachments[j].ID]; existing != "" {
					ag.Attachments[j].ShortID = existing
				} else {
					ag.Attachments[j].ShortID = DeriveShortID("att:"+ag.Attachments[j].ID, used)
					attShort[ag.Attachments[j].ID] = ag.Attachments[j].ShortID
				}
				updated++
			}
		}
	}
	return updated
}

func assignMessageShortIDs(msgs []ChatMessage, used map[string]bool) int {
	updated := 0
	for i := range msgs {
		if msgs[i].ShortID == "" {
			msgs[i].ShortID = DeriveShortID("msg:"+msgs[i].ID, used)
			updated++
		}
	}
	return updated
}

// BackfillShortIDs ensures every board entity, team, persona, and skill in the snapshot
// has a deterministic non-empty ShortID. Returns the count of newly backfilled entries.
func (s *WorkspaceSnapshot) BackfillShortIDs() int {
	updated := 0
	for i := range s.Boards {
		updated += s.Boards[i].BackfillShortIDs()
	}
	usedTeams := make(map[string]bool, len(s.Teams))
	for _, t := range s.Teams {
		if t.ShortID != "" {
			usedTeams[strings.ToLower(t.ShortID)] = true
		}
	}
	for i := range s.Teams {
		if s.Teams[i].ShortID == "" {
			s.Teams[i].ShortID = DeriveShortID("team:"+s.Teams[i].ID, usedTeams)
			updated++
		}
	}
	usedPersonas := make(map[string]bool, len(s.Personas))
	for _, p := range s.Personas {
		if p.ShortID != "" {
			usedPersonas[strings.ToLower(p.ShortID)] = true
		}
	}
	for i := range s.Personas {
		if s.Personas[i].ShortID == "" {
			s.Personas[i].ShortID = DeriveShortID("persona:"+s.Personas[i].ID, usedPersonas)
			updated++
		}
	}
	usedSkills := make(map[string]bool, len(s.Skills))
	for _, sk := range s.Skills {
		if sk.ShortID != "" {
			usedSkills[strings.ToLower(sk.ShortID)] = true
		}
	}
	for i := range s.Skills {
		if s.Skills[i].ShortID == "" {
			s.Skills[i].ShortID = DeriveShortID("skill:"+s.Skills[i].ID, usedSkills)
			updated++
		}
	}
	return updated
}
