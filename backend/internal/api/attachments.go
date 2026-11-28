package api

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/store"
)

const (
	maxAttachmentUploadBytes = 25 << 20 // 25 MiB
	maxExtractedTextBytes    = 16 * 1024
)

var (
	reUnsafeFilename = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	rePDFTextLit     = regexp.MustCompile(`\(([^()\\]*(?:\\.[^()\\]*)*)\)\s*Tj`)
	rePDFTextArr     = regexp.MustCompile(`\[(.*?)\]\s*TJ`)
	rePDFInnerStr    = regexp.MustCompile(`\(([^()\\]*(?:\\.[^()\\]*)*)\)`)
)

func (s *Server) attachmentsRootDir() string {
	if strings.TrimSpace(s.cfg.AttachmentsDir) != "" {
		return s.cfg.AttachmentsDir
	}
	return filepath.Join(os.TempDir(), "teef-attachments")
}

func sanitizeFileName(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	base = strings.ReplaceAll(base, "\x00", "")
	base = reUnsafeFilename.ReplaceAllString(base, "_")
	base = strings.Trim(base, "._")
	if base == "" {
		return "attachment.bin"
	}
	if len(base) > 120 {
		ext := filepath.Ext(base)
		base = base[:120-len(ext)] + ext
	}
	return base
}

func detectMimeType(fileName, declared string, data []byte) string {
	// Trust content over the client's claim for images and PDFs.
	if len(data) > 0 {
		sniffed := strings.Split(http.DetectContentType(data), ";")[0]
		if strings.HasPrefix(sniffed, "image/") || sniffed == "application/pdf" {
			return sniffed
		}
	}
	if d := strings.TrimSpace(strings.Split(declared, ";")[0]); d != "" && d != "application/octet-stream" {
		return d
	}
	if ext := strings.ToLower(filepath.Ext(fileName)); ext != "" {
		switch ext {
		case ".md", ".markdown":
			return "text/markdown"
		case ".fountain":
			return "text/plain"
		case ".mmd", ".mermaid":
			return "text/plain"
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".java", ".sql", ".yaml", ".yml", ".toml", ".sh", ".log":
			return "text/plain"
		case ".pdf":
			return "application/pdf"
		}
		if ct := mime.TypeByExtension(ext); ct != "" {
			return strings.Split(ct, ";")[0]
		}
	}
	if len(data) > 0 {
		return strings.Split(http.DetectContentType(data), ";")[0]
	}
	return "application/octet-stream"
}

func isCheapTextFile(fileName, mimeType string) bool {
	if strings.HasPrefix(mimeType, "text/") {
		return true
	}
	switch mimeType {
	case "application/json", "application/xml", "application/javascript", "application/x-yaml", "application/yaml", "application/csv", "image/svg+xml":
		return true
	}
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".txt", ".md", ".markdown", ".json", ".csv", ".tsv", ".xml", ".yaml", ".yml", ".toml",
		".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rb", ".rs", ".java", ".c", ".cpp", ".h",
		".sql", ".html", ".css", ".scss", ".sh", ".bash", ".zsh", ".log", ".env", ".ini", ".fountain", ".mmd", ".mermaid":
		return true
	}
	return false
}

// extractAttachmentText extracts plain text when cheap (UTF-8 text/code files and simple PDF text streams).
// Binary files (images, archives, scanned PDFs) return empty text so callers fall back to StoragePath.
func extractAttachmentText(fileName, mimeType string, data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	if isCheapTextFile(fileName, mimeType) {
		if !utf8.Valid(data) {
			return "", false
		}
		trimmed := strings.TrimSpace(string(data))
		if len(trimmed) > maxExtractedTextBytes {
			return trimmed[:maxExtractedTextBytes], true
		}
		return trimmed, false
	}
	if mimeType == "application/pdf" || strings.EqualFold(filepath.Ext(fileName), ".pdf") {
		txt := extractPDFTextCheap(data)
		if txt == "" {
			txt = extractPDFTextWithPdftotext(data)
		}
		if txt == "" {
			return "", false
		}
		if len(txt) > maxExtractedTextBytes {
			return txt[:maxExtractedTextBytes], true
		}
		return txt, false
	}
	return "", false
}

// extractPDFTextWithPdftotext shells out to pdftotext when installed; returns "" if missing or failing.
func extractPDFTextWithPdftotext(data []byte) string {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-q", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func extractPDFTextCheap(data []byte) string {
	var chunks []string
	collectFromBytes := func(b []byte) {
		for _, m := range rePDFTextLit.FindAllSubmatch(b, -1) {
			if s := unescapePDFString(string(m[1])); s != "" {
				chunks = append(chunks, s)
			}
		}
		for _, m := range rePDFTextArr.FindAllSubmatch(b, -1) {
			var line strings.Builder
			for _, inner := range rePDFInnerStr.FindAllSubmatch(m[1], -1) {
				line.WriteString(unescapePDFString(string(inner[1])))
			}
			if s := strings.TrimSpace(line.String()); s != "" {
				chunks = append(chunks, s)
			}
		}
	}

	collectFromBytes(data)

	// Also attempt FlateDecode streams using stdlib zlib.
	cursor := 0
	for cursor < len(data) {
		idx := bytes.Index(data[cursor:], []byte("stream"))
		if idx < 0 {
			break
		}
		start := cursor + idx + len("stream")
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		}
		endIdx := bytes.Index(data[start:], []byte("endstream"))
		if endIdx < 0 {
			break
		}
		streamBytes := bytes.TrimSpace(data[start : start+endIdx])
		cursor = start + endIdx + len("endstream")
		if len(streamBytes) < 2 || len(streamBytes) > 2<<20 {
			continue
		}
		if zr, err := zlib.NewReader(bytes.NewReader(streamBytes)); err == nil {
			if decoded, rErr := io.ReadAll(io.LimitReader(zr, 256*1024)); rErr == nil && len(decoded) > 0 {
				collectFromBytes(decoded)
			}
			_ = zr.Close()
		}
	}

	joined := strings.TrimSpace(strings.Join(chunks, "\n"))
	if !utf8.ValidString(joined) {
		return ""
	}
	return joined
}

func unescapePDFString(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '(', ')', '\\':
				b.WriteByte(s[i])
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		if s[i] >= 0x20 && s[i] <= 0x7e {
			b.WriteByte(s[i])
		}
	}
	return strings.TrimSpace(b.String())
}

func findParentGoalIDForPod(b *domain.Board, podID string) string {
	if podID == "" {
		return ""
	}
	for _, n := range b.Nodes {
		if n.Type != "goal" {
			continue
		}
		for _, tid := range n.SpawnedTaskIDs {
			if tid == podID {
				return n.ID
			}
		}
	}
	for _, e := range b.Edges {
		if e.TargetID == podID {
			for _, n := range b.Nodes {
				if n.ID == e.SourceID && n.Type == "goal" {
					return n.ID
				}
			}
		}
	}
	return ""
}

// attachmentDirective renders attachment references (path + extracted text) for a steering message.
func attachmentDirective(atts []domain.Attachment) string {
	var parts []string
	for _, a := range atts {
		part := fmt.Sprintf("Operator attached file @a:%s (%s, %s, path: %s).", a.ShortID, a.FileName, a.MimeType, a.StoragePath)
		if a.ExtractedText != "" {
			ex := a.ExtractedText
			if len(ex) > 2000 {
				ex = ex[:2000] + "…"
			}
			part += "\nExtracted content:\n" + ex
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "\n\n")
}

func isActivePod(n domain.CanvasNode) bool {
	return n.Type == "agent" && (n.Status == "running" || n.Status == "revising" || n.Status == "stuck")
}

// activePodsForGoal returns the in-flight task pods spawned by goalID.
func activePodsForGoal(b *domain.Board, goalID string) []domain.CanvasNode {
	var spawned map[string]bool
	for _, n := range b.Nodes {
		if n.Type == "goal" && n.ID == goalID {
			spawned = make(map[string]bool, len(n.SpawnedTaskIDs))
			for _, id := range n.SpawnedTaskIDs {
				spawned[id] = true
			}
			break
		}
	}
	var out []domain.CanvasNode
	for _, n := range b.Nodes {
		if spawned[n.ID] && isActivePod(n) {
			out = append(out, n)
		}
	}
	return out
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	board, ok := s.store.GetBoard(wsID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentUploadBytes+1024*1024)

	var fileName, mimeType, goalID, podID, source, messageID string
	var data []byte

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxAttachmentUploadBytes); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid multipart upload: " + err.Error()})
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "file field is required"})
			return
		}
		defer f.Close()
		var rErr error
		data, rErr = io.ReadAll(io.LimitReader(f, maxAttachmentUploadBytes+1))
		if rErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "failed reading uploaded file"})
			return
		}
		if int64(len(data)) > maxAttachmentUploadBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "file exceeds 25MB limit"})
			return
		}
		fileName = hdr.Filename
		mimeType = hdr.Header.Get("Content-Type")
		goalID = strings.TrimSpace(r.FormValue("goalId"))
		if goalID == "" {
			goalID = strings.TrimSpace(r.FormValue("goal_id"))
		}
		podID = strings.TrimSpace(r.FormValue("podId"))
		if podID == "" {
			podID = strings.TrimSpace(r.FormValue("pod_id"))
		}
		source = strings.TrimSpace(r.FormValue("source"))
		messageID = strings.TrimSpace(r.FormValue("messageId"))
	} else {
		var body struct {
			FileName      string `json:"fileName"`
			MimeType      string `json:"mimeType"`
			ContentBase64 string `json:"contentBase64"`
			ContentText   string `json:"contentText"`
			GoalID        string `json:"goalId"`
			PodID         string `json:"podId"`
			Source        string `json:"source"`
			MessageID     string `json:"messageId"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid upload payload"})
			return
		}
		fileName = strings.TrimSpace(body.FileName)
		if fileName == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "fileName required"})
			return
		}
		if body.ContentBase64 != "" {
			decoded, err := base64.StdEncoding.DecodeString(body.ContentBase64)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid contentBase64"})
				return
			}
			data = decoded
		} else {
			data = []byte(body.ContentText)
		}
		if int64(len(data)) > maxAttachmentUploadBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "file exceeds 25MB limit"})
			return
		}
		mimeType = body.MimeType
		goalID = strings.TrimSpace(body.GoalID)
		podID = strings.TrimSpace(body.PodID)
		source = strings.TrimSpace(body.Source)
		messageID = strings.TrimSpace(body.MessageID)
	}

	// Reject cross-workspace or nonexistent goalId/podId links before writing to disk.
	if goalID != "" {
		resolvedGoal := ""
		for _, n := range board.Nodes {
			if n.Type == "goal" && (n.ID == goalID || (n.ShortID != "" && strings.EqualFold(n.ShortID, goalID))) {
				resolvedGoal = n.ID
				break
			}
		}
		if resolvedGoal == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "goal not found in workspace"})
			return
		}
		goalID = resolvedGoal
	}
	if podID != "" {
		resolvedPod := ""
		for _, n := range board.Nodes {
			if n.Type == "agent" && (n.ID == podID || (n.ShortID != "" && strings.EqualFold(n.ShortID, podID))) {
				resolvedPod = n.ID
				break
			}
		}
		if resolvedPod == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "pod not found in workspace"})
			return
		}
		podID = resolvedPod
	}

	safeName := sanitizeFileName(fileName)
	detectedMime := detectMimeType(safeName, mimeType, data)
	attID := uid("att")

	wsDir := filepath.Join(s.attachmentsRootDir(), sanitizeFileName(wsID))
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to create attachment directory"})
		return
	}
	diskPath := filepath.Join(wsDir, attID+"-"+safeName)
	if err := os.WriteFile(diskPath, data, 0o600); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to save attachment"})
		return
	}

	extractedText, textTruncated := extractAttachmentText(safeName, detectedMime, data)
	if source == "" {
		if podID != "" {
			source = "agent_chat"
		} else {
			source = "orchestrator_chat"
		}
	}

	att := domain.Attachment{
		ID:            attID,
		WorkspaceID:   wsID,
		GoalID:        goalID,
		PodID:         podID,
		MessageID:     messageID,
		Source:        source,
		FileName:      safeName,
		MimeType:      detectedMime,
		SizeBytes:     int64(len(data)),
		StoragePath:   diskPath,
		DownloadURL:   fmt.Sprintf("/api/workspaces/%s/attachments/%s/content", wsID, attID),
		ExtractedText: extractedText,
		TextTruncated: textTruncated,
		UploadedBy:    "Operator",
		CreatedAt:     "Just now",
	}

	var createdNode domain.CanvasNode
	var steerTargets []domain.CanvasNode

	updated, err := s.store.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		if att.PodID != "" && att.GoalID == "" {
			att.GoalID = findParentGoalIDForPod(b, att.PodID)
		}

		// Position attachment node cleanly near linked pod/goal or in open space.
		nodeX, nodeY := 96.0, 720.0
		attCount := 0
		for _, n := range b.Nodes {
			if n.Type == "attachment" {
				attCount++
			}
			if att.PodID != "" && n.ID == att.PodID {
				nodeX = n.X
				nodeY = n.Y + n.Height + 24
				if isActivePod(n) {
					steerTargets = append(steerTargets, n)
				}
			} else if att.PodID == "" && att.GoalID != "" && n.ID == att.GoalID {
				nodeX = n.X
				nodeY = n.Y + n.Height + 24
			}
		}
		nodeX += float64(attCount%3) * 260

		if att.PodID == "" && att.GoalID != "" {
			steerTargets = activePodsForGoal(b, att.GoalID)
		}

		b.Attachments = append(b.Attachments, att)
		previewText := extractedText
		if len(previewText) > 280 {
			previewText = previewText[:280] + "…"
		}
		createdNode = domain.CanvasNode{
			ID:           uid("attnode"),
			Type:         "attachment",
			Title:        att.FileName,
			FilePath:     att.StoragePath,
			Summary:      fmt.Sprintf("%s · %d bytes", att.MimeType, att.SizeBytes),
			Text:         previewText,
			CreatedBy:    "operator",
			Author:       "Operator",
			AttachmentID: att.ID,
			MimeType:     att.MimeType,
			SizeBytes:    att.SizeBytes,
			DownloadURL:  att.DownloadURL,
			GoalID:       att.GoalID,
			PodID:        att.PodID,
			X:            nodeX,
			Y:            nodeY,
			Width:        248,
			Height:       136,
			ZIndex:       15,
		}
		b.Nodes = append(b.Nodes, createdNode)

		if att.PodID != "" {
			b.Edges = append(b.Edges, domain.CanvasEdge{
				ID: uid("edge"), SourceID: createdNode.ID, TargetID: att.PodID, Kind: "context", Label: "Attachment",
			})
		} else if att.GoalID != "" {
			b.Edges = append(b.Edges, domain.CanvasEdge{
				ID: uid("edge"), SourceID: createdNode.ID, TargetID: att.GoalID, Kind: "context", Label: "Attachment",
			})
		}

		b.AssignShortIDs()
		// Sync assigned shortId back onto return values.
		att = b.Attachments[len(b.Attachments)-1]
		createdNode = b.Nodes[len(b.Nodes)-1]

		b.Activities = append([]domain.ActivityItem{{
			ID:        uid("act"),
			Actor:     "Operator",
			Action:    "attached " + att.FileName,
			Detail:    fmt.Sprintf("@a:%s (%s, %d bytes)", att.ShortID, att.MimeType, att.SizeBytes),
			NodeID:    createdNode.ID,
			Timestamp: "Just now",
			Kind:      "system",
		}}, b.Activities...)
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		_ = os.Remove(diskPath)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}

	// Mid-flight: forward the file reference (and extracted text) to the active pod(s) it belongs to.
	for _, pod := range steerTargets {
		s.scheduler.SteerPod(wsID, pod, attachmentDirective([]domain.Attachment{att}))
	}

	s.hub.Broadcast(wsID, protocol.EventAttachmentAdded, map[string]any{
		"workspaceId": wsID,
		"goalId":      att.GoalID,
		"podId":       att.PodID,
		"attachment":  att,
		"node":        createdNode,
		"board":       updated,
	})
	s.hub.Broadcast(wsID, protocol.EventNodeUpsert, updated)

	writeJSON(w, http.StatusCreated, map[string]any{
		"attachment": att,
		"node":       createdNode,
		"board":      updated,
	})
}

func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	goalFilter := strings.TrimSpace(r.URL.Query().Get("goalId"))
	podFilter := strings.TrimSpace(r.URL.Query().Get("podId"))
	out, err := s.store.ListAttachmentsForWorkspace(wsID, goalFilter, podFilter)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	wsID, attID := r.PathValue("id"), r.PathValue("attachmentId")
	att, found := s.store.GetAttachmentForWorkspace(wsID, attID)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "attachment not found"})
		return
	}
	writeJSON(w, http.StatusOK, att)
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	wsID, attID := r.PathValue("id"), r.PathValue("attachmentId")
	att, found := s.store.GetAttachmentForWorkspace(wsID, attID)
	if !found || att.StoragePath == "" {
		http.NotFound(w, r)
		return
	}
	raw, err := os.ReadFile(att.StoragePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	disp := "attachment"
	if inlineSafeMime(att.MimeType) && r.URL.Query().Get("download") != "1" && r.URL.Query().Get("download") != "true" {
		disp = "inline"
	}
	w.Header().Set("Content-Type", att.MimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disp, path.Base(att.FileName)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// inlineSafeMime reports types that are safe to render in the browser from the app origin.
func inlineSafeMime(m string) bool {
	switch m {
	case "application/pdf", "text/plain", "text/markdown", "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	wsID, attID := r.PathValue("id"), r.PathValue("attachmentId")
	var diskPath string
	updated, err := s.store.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		found := false
		nextAtts := make([]domain.Attachment, 0, len(b.Attachments))
		var targetID string
		for _, a := range b.Attachments {
			if a.ID == attID || strings.EqualFold(a.ShortID, attID) {
				found = true
				targetID = a.ID
				diskPath = a.StoragePath
				continue
			}
			nextAtts = append(nextAtts, a)
		}
		if !found {
			return store.ErrNotFound
		}
		b.Attachments = nextAtts
		removedNodes := make(map[string]bool)
		nextNodes := make([]domain.CanvasNode, 0, len(b.Nodes))
		for _, n := range b.Nodes {
			if n.Type == "attachment" && n.AttachmentID == targetID {
				removedNodes[n.ID] = true
				continue
			}
			nextNodes = append(nextNodes, n)
		}
		b.Nodes = nextNodes
		nextEdges := make([]domain.CanvasEdge, 0, len(b.Edges))
		for _, e := range b.Edges {
			if !removedNodes[e.SourceID] && !removedNodes[e.TargetID] {
				nextEdges = append(nextEdges, e)
			}
		}
		b.Edges = nextEdges
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "attachment not found"})
		return
	}
	if diskPath != "" {
		_ = os.Remove(diskPath)
	}
	s.hub.Broadcast(wsID, protocol.EventNodeDelete, updated)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": attID, "board": updated})
}

// handleAgentChatMessage sends an operator message (with optional attachments) directly to a task pod mid-flight.
func (s *Server) handleAgentChatMessage(w http.ResponseWriter, r *http.Request) {
	wsID, agentID := r.PathValue("id"), r.PathValue("agentId")
	var body struct {
		Text          string   `json:"text"`
		AttachmentIDs []string `json:"attachmentIds"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" && len(body.AttachmentIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "text or attachmentIds required"})
		return
	}

	var targetPod *domain.CanvasNode
	var linkedAtts []domain.Attachment
	updated, err := s.store.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		podIdx := -1
		for i := range b.Nodes {
			if b.Nodes[i].Type == "agent" && (b.Nodes[i].ID == agentID || (b.Nodes[i].ShortID != "" && strings.EqualFold(b.Nodes[i].ShortID, agentID))) {
				podIdx = i
				break
			}
		}
		if podIdx == -1 {
			return store.ErrNotFound
		}
		realAgentID := b.Nodes[podIdx].ID
		parentGoalID := findParentGoalIDForPod(b, realAgentID)
		attSet := make(map[string]bool, len(body.AttachmentIDs))
		for _, aid := range body.AttachmentIDs {
			trimmed := strings.TrimSpace(aid)
			if trimmed == "" {
				continue
			}
			matched := false
			for _, a := range b.Attachments {
				if (a.WorkspaceID == "" || a.WorkspaceID == wsID) && (a.ID == trimmed || (a.ShortID != "" && strings.EqualFold(a.ShortID, trimmed))) {
					attSet[a.ID] = true
					matched = true
					break
				}
			}
			if !matched {
				return store.ErrNotFound
			}
		}
		for i := range b.Attachments {
			if attSet[b.Attachments[i].ID] {
				b.Attachments[i].PodID = realAgentID
				if b.Attachments[i].GoalID == "" && parentGoalID != "" {
					b.Attachments[i].GoalID = parentGoalID
				}
				linkedAtts = append(linkedAtts, b.Attachments[i])
			}
		}
		for i := range b.Nodes {
			if b.Nodes[i].Type == "attachment" && attSet[b.Nodes[i].AttachmentID] {
				b.Nodes[i].PodID = realAgentID
				if b.Nodes[i].GoalID == "" && parentGoalID != "" {
					b.Nodes[i].GoalID = parentGoalID
				}
				hasEdge := false
				for _, e := range b.Edges {
					if e.SourceID == b.Nodes[i].ID && e.TargetID == realAgentID {
						hasEdge = true
						break
					}
				}
				if !hasEdge {
					b.Edges = append(b.Edges, domain.CanvasEdge{
						ID: uid("edge"), SourceID: b.Nodes[i].ID, TargetID: realAgentID, Kind: "context", Label: "Attachment",
					})
				}
			}
		}

		pod := &b.Nodes[podIdx]
		if text != "" {
			pod.Logs = append(pod.Logs, "Operator chat: "+text)
			pod.TerminalLines = append(pod.TerminalLines, domain.TerminalLine{
				ID: uid("tl"), Time: "Just now", Kind: "warn", Text: "Operator: " + text,
			})
		}
		for _, a := range linkedAtts {
			pod.Logs = append(pod.Logs, fmt.Sprintf("Attached @a:%s (%s)", a.ShortID, a.FileName))
		}
		cp := *pod
		targetPod = &cp
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent pod not found"})
		return
	}

	var dirParts []string
	if text != "" {
		dirParts = append(dirParts, text)
	}
	if len(linkedAtts) > 0 {
		dirParts = append(dirParts, attachmentDirective(linkedAtts))
	}
	if targetPod != nil && len(dirParts) > 0 {
		s.scheduler.SteerPod(wsID, *targetPod, strings.Join(dirParts, "\n\n"))
	}
	s.hub.Broadcast(wsID, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"pod":         targetPod,
		"attachments": linkedAtts,
		"board":       updated,
	})
}
