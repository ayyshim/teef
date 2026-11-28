package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ayyshim/teef/backend/internal/daemon"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/orchestrator"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
)

func uploadMultipart(t *testing.T, h http.Handler, url, filename string, content []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("WriteField %s: %v", k, err)
		}
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, url, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestAttachmentsUploadStorageCanvasAndContextInjection(t *testing.T) {
	st, err := store.New(context.Background(), nil, true)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	hub := ws.NewHub()
	sched := scheduler.New(st, hub, true)
	attDir := t.TempDir()
	srv := NewServer(Config{
		PublicURL:      "http://localhost:8080",
		AuthRequired:   false,
		SimMode:        true,
		AttachmentsDir: attDir,
	}, st, hub, sched)
	h := srv.Handler()

	// Create a clean workspace with a team
	rrWS := doReq(h, http.MethodPost, "/api/workspaces", map[string]any{
		"name": "Attachments WS", "starterTeamId": "team-fullstack",
	})
	if rrWS.Code != http.StatusCreated {
		t.Fatalf("create ws: %d %s", rrWS.Code, rrWS.Body.String())
	}
	var board domain.Board
	_ = json.Unmarshal(rrWS.Body.Bytes(), &board)
	wsID := board.ID

	// 1. Upload text spec at goal start (before goal exists)
	rrTxt := uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "requirements.md",
		[]byte("# API Requirements\nLatency must stay below 100ms."), map[string]string{"source": "orchestrator_chat"})
	if rrTxt.Code != http.StatusCreated {
		t.Fatalf("upload text failed: %d %s", rrTxt.Code, rrTxt.Body.String())
	}
	var txtResp struct {
		Attachment domain.Attachment `json:"attachment"`
		Node       domain.CanvasNode `json:"node"`
		Board      domain.Board      `json:"board"`
	}
	_ = json.Unmarshal(rrTxt.Body.Bytes(), &txtResp)
	if txtResp.Attachment.ShortID == "" || txtResp.Node.ShortID != txtResp.Attachment.ShortID {
		t.Fatalf("expected matching shortId on attachment and canvas node: att=%+v node=%+v", txtResp.Attachment, txtResp.Node)
	}
	if !strings.Contains(txtResp.Attachment.ExtractedText, "Latency must stay below 100ms.") {
		t.Fatalf("expected cheap text extraction for markdown, got %q", txtResp.Attachment.ExtractedText)
	}
	if _, err := os.Stat(txtResp.Attachment.StoragePath); err != nil {
		t.Fatalf("attachment file not written to disk: %v", err)
	}

	// 2. Upload minimal PDF with embedded text operator -> cheap PDF extraction works
	minimalPDF := []byte("%PDF-1.4\n1 0 obj <<>> stream\nBT (Quarterly Revenue Plan 2026) Tj ET\nendstream endobj\n%%EOF")
	rrPDF := uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "brief.pdf", minimalPDF, map[string]string{"source": "orchestrator_chat"})
	if rrPDF.Code != http.StatusCreated {
		t.Fatalf("upload pdf failed: %d %s", rrPDF.Code, rrPDF.Body.String())
	}
	var pdfResp struct {
		Attachment domain.Attachment `json:"attachment"`
	}
	_ = json.Unmarshal(rrPDF.Body.Bytes(), &pdfResp)
	if pdfResp.Attachment.MimeType != "application/pdf" || !strings.Contains(pdfResp.Attachment.ExtractedText, "Quarterly Revenue Plan 2026") {
		t.Fatalf("expected PDF mime & extracted text, got %+v", pdfResp.Attachment)
	}

	// 3. Upload binary PNG image -> no text extraction, file path persisted & downloadable
	pngHeader := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
	rrPNG := uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "mockup.png", pngHeader, map[string]string{"source": "orchestrator_chat"})
	if rrPNG.Code != http.StatusCreated {
		t.Fatalf("upload png failed: %d %s", rrPNG.Code, rrPNG.Body.String())
	}
	var pngResp struct {
		Attachment domain.Attachment `json:"attachment"`
	}
	_ = json.Unmarshal(rrPNG.Body.Bytes(), &pngResp)
	if pngResp.Attachment.ExtractedText != "" || pngResp.Attachment.StoragePath == "" {
		t.Fatalf("expected binary PNG to use file path without text extraction: %+v", pngResp.Attachment)
	}

	// Verify content download endpoint streams exact bytes
	rrDown := doReq(h, http.MethodGet, pngResp.Attachment.DownloadURL, nil)
	if rrDown.Code != http.StatusOK || !bytes.Equal(rrDown.Body.Bytes(), pngHeader) {
		t.Fatalf("download mismatch: code=%d len=%d", rrDown.Code, rrDown.Body.Len())
	}

	// 4. Send orchestrator message creating a goal with goal-start attachmentIds -> links attachments to new goal
	rrGoal := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/orchestrator/messages", map[string]any{
		"text":          "New goal: Implement low-latency API gateway",
		"attachmentIds": []string{txtResp.Attachment.ID, pngResp.Attachment.ID},
	})
	if rrGoal.Code != http.StatusOK {
		t.Fatalf("create goal with attachments: %d %s", rrGoal.Code, rrGoal.Body.String())
	}
	var goalResp struct {
		Board domain.Board `json:"board"`
	}
	_ = json.Unmarshal(rrGoal.Body.Bytes(), &goalResp)
	var goalID, podID string
	for _, n := range goalResp.Board.Nodes {
		if n.Type == "goal" {
			goalID = n.ID
		}
	}
	if goalID == "" {
		t.Fatalf("expected goal node created")
	}

	// Approve plan to materialize pods for mid-flight agent chat attachment test
	rrApp := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/goals/"+goalID+"/approve-plan", nil)
	if rrApp.Code != http.StatusOK {
		t.Fatalf("approve plan failed: %d %s", rrApp.Code, rrApp.Body.String())
	}
	var appResp struct {
		Board domain.Board `json:"board"`
	}
	_ = json.Unmarshal(rrApp.Body.Bytes(), &appResp)
	for _, n := range appResp.Board.Nodes {
		if n.Type == "agent" && podID == "" {
			podID = n.ID
		}
	}
	if podID == "" {
		t.Fatalf("expected pod created after plan approval")
	}

	// Filter attachments by goalId -> both goal-start attachments are linked!
	rrListGoal := doReq(h, http.MethodGet, "/api/workspaces/"+wsID+"/attachments?goalId="+goalID, nil)
	var goalAtts []domain.Attachment
	_ = json.Unmarshal(rrListGoal.Body.Bytes(), &goalAtts)
	if len(goalAtts) != 2 {
		t.Fatalf("expected 2 attachments linked to goal %s, got %+v", goalID, goalAtts)
	}

	// 5. Upload mid-flight attachment from agent chat (linked to pod + inferred goal)
	if podID != "" {
		rrPodAtt := uploadMultipart(t, h, "/api/workspaces/"+wsID+"/attachments", "trace.log",
			[]byte("ERROR: timeout on upstream 504"), map[string]string{"podId": podID, "source": "agent_chat"})
		if rrPodAtt.Code != http.StatusCreated {
			t.Fatalf("upload pod attachment: %d %s", rrPodAtt.Code, rrPodAtt.Body.String())
		}
		var podAttResp struct {
			Attachment domain.Attachment `json:"attachment"`
		}
		_ = json.Unmarshal(rrPodAtt.Body.Bytes(), &podAttResp)
		if podAttResp.Attachment.PodID != podID || podAttResp.Attachment.GoalID != goalID {
			t.Fatalf("expected pod attachment linked to pod=%s goal=%s, got %+v", podID, goalID, podAttResp.Attachment)
		}

		// Agent chat message referencing attachment
		rrAgentMsg := doReq(h, http.MethodPost, "/api/workspaces/"+wsID+"/tasks/"+podID+"/messages", map[string]any{
			"text":          "Check the 504 trace",
			"attachmentIds": []string{podAttResp.Attachment.ID},
		})
		if rrAgentMsg.Code != http.StatusOK {
			t.Fatalf("agent chat message failed: %d %s", rrAgentMsg.Code, rrAgentMsg.Body.String())
		}
	}

	// 6. Verify Orchestrator prompt includes attached files & extracted text / path
	latestBoard, _ := st.GetBoard(wsID)
	_, orchPrompt := orchestrator.BuildOrchestratorPrompts(domain.OrchestratorConfig{}, orchestrator.ThinkInput{
		Board:    latestBoard,
		UserText: "Review the attached specs",
		Options:  orchestrator.Options{AttachmentIDs: []string{txtResp.Attachment.ID, pngResp.Attachment.ID}},
	})
	for _, want := range []string{"ATTACHED FILES IN THIS MESSAGE", "Latency must stay below 100ms.", pngResp.Attachment.StoragePath} {
		if !strings.Contains(orchPrompt, want) {
			t.Errorf("orchestrator prompt missing %q;\ngot:\n%s", want, orchPrompt)
		}
	}

	// 7. Verify Agent task prompt renders attachments (both extracted text and binary file path)
	taskPrompt := daemon.AssembleTaskPrompt(protocol.DispatchJobPayload{
		Title:  "Build Gateway",
		Prompt: "Implement low-latency API",
		Attachments: []protocol.AttachmentContext{
			{ID: txtResp.Attachment.ID, ShortID: txtResp.Attachment.ShortID, FileName: "requirements.md", MimeType: "text/markdown", SizeBytes: txtResp.Attachment.SizeBytes, FilePath: txtResp.Attachment.StoragePath, ExtractedText: txtResp.Attachment.ExtractedText},
			{ID: pngResp.Attachment.ID, ShortID: pngResp.Attachment.ShortID, FileName: "mockup.png", MimeType: "image/png", SizeBytes: pngResp.Attachment.SizeBytes, FilePath: pngResp.Attachment.StoragePath},
		},
	})
	for _, want := range []string{"Attachments", "Latency must stay below 100ms.", pngResp.Attachment.StoragePath, "@a:" + txtResp.Attachment.ShortID} {
		if !strings.Contains(taskPrompt, want) {
			t.Errorf("agent task prompt missing %q;\ngot:\n%s", want, taskPrompt)
		}
	}

	// 8. Delete attachment cleans up disk, metadata, and canvas node
	rrDel := doReq(h, http.MethodDelete, "/api/workspaces/"+wsID+"/attachments/"+pdfResp.Attachment.ID, nil)
	if rrDel.Code != http.StatusOK {
		t.Fatalf("delete attachment failed: %d %s", rrDel.Code, rrDel.Body.String())
	}
	if _, err := os.Stat(pdfResp.Attachment.StoragePath); !os.IsNotExist(err) {
		t.Fatalf("expected deleted attachment file removed from disk")
	}
}
