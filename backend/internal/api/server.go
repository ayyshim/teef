package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/artifacts"
	"github.com/ayyshim/teef/backend/internal/auth"
	"github.com/ayyshim/teef/backend/internal/avatar"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/notify"
	"github.com/ayyshim/teef/backend/internal/orchestrator"
	"github.com/ayyshim/teef/backend/internal/protocol"
	"github.com/ayyshim/teef/backend/internal/scheduler"
	"github.com/ayyshim/teef/backend/internal/store"
	"github.com/ayyshim/teef/backend/internal/ws"
	"github.com/google/uuid"
)

type Config struct {
	PublicURL      string
	AuthRequired   bool
	SimMode        bool
	WebFS          fs.FS
	WebDir         string
	AttachmentsDir string
}

type Server struct {
	cfg       Config
	store     *store.Store
	hub       *ws.Hub
	scheduler *scheduler.Scheduler
	mailer    auth.MailerConfig
	mux       *http.ServeMux

	thinkingMu    sync.Mutex
	thinkingCount map[string]int
}

func NewServer(cfg Config, st *store.Store, hub *ws.Hub, sched *scheduler.Scheduler) *Server {
	s := &Server{
		cfg:           cfg,
		store:         st,
		hub:           hub,
		scheduler:     sched,
		mailer:        auth.LoadMailerConfigFromEnv(),
		mux:           http.NewServeMux(),
		thinkingCount: make(map[string]int),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// Health, Setup, Settings & Auth
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/setup/status", s.handleSetupStatus)
	s.mux.HandleFunc("POST /api/setup/complete", s.handleCompleteSetup)
	s.mux.HandleFunc("POST /api/setup/test-email", s.handleTestEmail)
	s.mux.HandleFunc("POST /api/setup/test-discord", s.handleTestDiscord)
	s.mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleGetSettings))
	s.mux.HandleFunc("PUT /api/settings", s.requireAdmin(s.handleUpdateSettings))
	s.mux.HandleFunc("POST /api/settings/test-email", s.requireAdmin(s.handleTestEmail))
	s.mux.HandleFunc("POST /api/settings/test-discord", s.requireAdmin(s.handleTestDiscord))
	s.mux.HandleFunc("POST /api/settings/test-orchestrator", s.requireAdmin(s.handleTestOrchestrator))
	s.mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("POST /api/auth/magic-link", s.handleRequestMagicLink)
	s.mux.HandleFunc("POST /api/auth/verify", s.handleVerifyMagicLink)
	s.mux.HandleFunc("GET /api/auth/verify", s.handleVerifyMagicLink)
	s.mux.HandleFunc("POST /api/auth/totp/verify", s.requireSessionAllowPendingTOTP(s.handleVerifyTOTP))
	s.mux.HandleFunc("POST /api/auth/totp/setup", s.requireAuth(s.handleTOTPSetup))
	s.mux.HandleFunc("POST /api/auth/totp/confirm", s.requireAuth(s.handleTOTPConfirm))
	s.mux.HandleFunc("POST /api/auth/totp/disable", s.requireAuth(s.handleTOTPDisable))
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)

	// Full snapshot, avatars & presets
	s.mux.HandleFunc("GET /api/avatars/rings", s.handleAvatarRings)
	s.mux.HandleFunc("GET /api/state", s.requireAuth(s.handleGetState))
	s.mux.HandleFunc("POST /api/reset-presets", s.requireAuth(s.handleResetPresets))
	s.mux.HandleFunc("POST /api/workspaces/{id}/reset-presets", s.requireAuth(s.handleResetPresets))

	// Workspaces & Spatial State
	s.mux.HandleFunc("GET /api/workspaces", s.requireAuth(s.handleListWorkspaces))
	s.mux.HandleFunc("POST /api/workspaces", s.requireAuth(s.handleCreateWorkspace))
	s.mux.HandleFunc("GET /api/workspaces/{id}", s.requireAuth(s.handleGetWorkspace))
	s.mux.HandleFunc("PATCH /api/workspaces/{id}", s.requireAuth(s.handlePatchWorkspace))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}", s.requireAuth(s.handleDeleteWorkspace))
	s.mux.HandleFunc("PATCH /api/workspaces/{id}/nodes/batch", s.requireAuth(s.handleBatchNodes))
	s.mux.HandleFunc("POST /api/workspaces/{id}/operator-nodes", s.requireAuth(s.handleCreateOperatorNode))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}/nodes", s.requireAuth(s.handleDeleteOperatorNodes))
	s.mux.HandleFunc("GET /api/workspaces/{id}/goals", s.requireAuth(s.handleListGoals))
	s.mux.HandleFunc("GET /api/workspaces/{id}/goals/{goalId}", s.requireAuth(s.handleGetGoal))
	s.mux.HandleFunc("GET /api/workspaces/{id}/pods", s.requireAuth(s.handleListPods))
	s.mux.HandleFunc("GET /api/workspaces/{id}/pods/{podId}", s.requireAuth(s.handleGetPod))
	s.mux.HandleFunc("GET /api/workspaces/{id}/outputs", s.requireAuth(s.handleListOutputs))
	s.mux.HandleFunc("GET /api/workspaces/{id}/outputs/{outputId}", s.requireAuth(s.handleGetOutput))
	s.mux.HandleFunc("GET /api/workspaces/{id}/memory", s.requireAuth(s.handleListMemory))
	s.mux.HandleFunc("GET /api/workspaces/{id}/memory/{nodeId}", s.requireAuth(s.handleGetMemory))
	s.mux.HandleFunc("POST /api/workspaces/{id}/memory", s.requireAuth(s.handleAddMemoryEntry))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}/memory/{nodeId}/entries/{entryId}", s.requireAuth(s.handleDeleteMemoryEntry))
	s.mux.HandleFunc("POST /api/workspaces/{id}/tidy", s.requireAuth(s.handleTidyWorkspace))
	s.mux.HandleFunc("GET /api/workspaces/{id}/export", s.requireAuth(s.handleExportWorkspace))
	s.mux.HandleFunc("POST /api/workspaces/import", s.requireAuth(s.handleImportWorkspace))

	// Orchestrator & Goal Lifecycle
	s.mux.HandleFunc("POST /api/workspaces/{id}/orchestrator/messages", s.requireAuth(s.handleOrchestratorMessage))
	s.mux.HandleFunc("GET /api/workspaces/{id}/suggestions", s.requireAuth(s.handleSuggestions))
	s.mux.HandleFunc("POST /api/workspaces/{id}/goals/{goalId}/approve-plan", s.requireAuth(s.handleApproveGoalPlan))
	s.mux.HandleFunc("POST /api/workspaces/{id}/goals/{goalId}/reject-plan", s.requireAuth(s.handleRejectGoalPlan))
	s.mux.HandleFunc("POST /api/workspaces/{id}/goals/{goalId}/approve-close", s.requireAuth(s.handleApproveCloseGoal))
	s.mux.HandleFunc("POST /api/workspaces/{id}/goals/{goalId}/request-close-changes", s.requireAuth(s.handleRequestCloseChanges))
	s.mux.HandleFunc("POST /api/workspaces/{id}/goals/{goalId}/close", s.requireAuth(s.handleCloseGoal))
	s.mux.HandleFunc("POST /api/workspaces/{id}/goals/{goalId}/disband", s.requireAuth(s.handleDisbandGoal))
	s.mux.HandleFunc("POST /api/workspaces/{id}/tasks/{agentId}/disband", s.requireAuth(s.handleDisbandTask))
	s.mux.HandleFunc("POST /api/workspaces/{id}/tasks/{agentId}/messages", s.requireAuth(s.handleAgentChatMessage))
	s.mux.HandleFunc("POST /api/workspaces/{id}/archives/{archiveId}/reopen", s.requireAuth(s.handleReopenArchive))

	// Attachments
	s.mux.HandleFunc("POST /api/workspaces/{id}/attachments", s.requireAuth(s.handleUploadAttachment))
	s.mux.HandleFunc("GET /api/workspaces/{id}/browser", s.requireAuth(s.handleListBrowserSessions))
	s.mux.HandleFunc("POST /api/workspaces/{id}/browser/{podId}/takeover", s.requireAuth(s.handleBrowserControl("takeover")))
	s.mux.HandleFunc("POST /api/workspaces/{id}/browser/{podId}/handback", s.requireAuth(s.handleBrowserControl("handback")))
	s.mux.HandleFunc("POST /api/workspaces/{id}/browser/{podId}/input", s.requireAuth(s.handleBrowserInput))
	s.mux.HandleFunc("GET /api/workspaces/{id}/attachments", s.requireAuth(s.handleListAttachments))
	s.mux.HandleFunc("GET /api/workspaces/{id}/attachments/{attachmentId}", s.requireAuth(s.handleGetAttachment))
	s.mux.HandleFunc("GET /api/workspaces/{id}/attachments/{attachmentId}/content", s.requireAuth(s.handleDownloadAttachment))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}/attachments/{attachmentId}", s.requireAuth(s.handleDeleteAttachment))

	// Inbox Gates & Output Reviews
	s.mux.HandleFunc("POST /api/workspaces/{id}/inbox/{itemId}/resolve", s.requireAuth(s.handleResolveInbox))
	s.mux.HandleFunc("POST /api/workspaces/{id}/diffs/{diffId}/approve", s.requireAuth(s.handleApproveDiff))
	s.mux.HandleFunc("POST /api/workspaces/{id}/diffs/{diffId}/request-changes", s.requireAuth(s.handleRequestDiffChanges))
	s.mux.HandleFunc("POST /api/workspaces/{id}/diffs/{diffId}/comments", s.requireAuth(s.handleAddDiffComment))
	s.mux.HandleFunc("POST /api/workspaces/{id}/diffs/{diffId}/comments/{commentId}/toggle", s.requireAuth(s.handleToggleDiffComment))
	s.mux.HandleFunc("GET /api/workspaces/{id}/diffs/{diffId}/download", s.requireAuth(s.handleDownloadDiff))

	// Hub Studio: Teams, Library, Devices & Mounts
	s.mux.HandleFunc("GET /api/workspaces/{id}/teams", s.requireAuth(s.handleListTeams))
	s.mux.HandleFunc("GET /api/workspaces/{id}/teams/{teamId}", s.requireAuth(s.handleGetTeam))
	s.mux.HandleFunc("POST /api/workspaces/{id}/teams", s.requireAuth(s.handleSaveTeam))
	s.mux.HandleFunc("PUT /api/workspaces/{id}/teams/{teamId}", s.requireAuth(s.handleSaveTeam))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}/teams/{teamId}", s.requireAuth(s.handleDeleteTeam))
	s.mux.HandleFunc("POST /api/workspaces/{id}/active-team", s.requireAuth(s.handleSetActiveTeam))

	// Legacy unscoped team routes
	s.mux.HandleFunc("GET /api/teams", s.requireAuth(s.handleListTeams))
	s.mux.HandleFunc("POST /api/teams", s.requireAuth(s.handleSaveTeam))
	s.mux.HandleFunc("PUT /api/teams/{teamId}", s.requireAuth(s.handleSaveTeam))
	s.mux.HandleFunc("DELETE /api/teams/{teamId}", s.requireAuth(s.handleDeleteTeam))

	// Workspace-scoped Personas & Skills (presets + workspace custom entries)
	s.mux.HandleFunc("GET /api/workspaces/{id}/personas", s.requireAuth(s.handleListPersonas))
	s.mux.HandleFunc("GET /api/workspaces/{id}/personas/{personaId}", s.requireAuth(s.handleGetPersona))
	s.mux.HandleFunc("POST /api/workspaces/{id}/personas", s.requireAuth(s.handleSavePersona))
	s.mux.HandleFunc("PUT /api/workspaces/{id}/personas/{personaId}", s.requireAuth(s.handleSavePersona))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}/personas/{personaId}", s.requireAuth(s.handleDeletePersona))

	s.mux.HandleFunc("GET /api/workspaces/{id}/skills", s.requireAuth(s.handleListSkills))
	s.mux.HandleFunc("GET /api/workspaces/{id}/skills/{skillId}", s.requireAuth(s.handleGetSkill))
	s.mux.HandleFunc("POST /api/workspaces/{id}/skills", s.requireAuth(s.handleSaveSkill))
	s.mux.HandleFunc("PUT /api/workspaces/{id}/skills/{skillId}", s.requireAuth(s.handleSaveSkill))
	s.mux.HandleFunc("DELETE /api/workspaces/{id}/skills/{skillId}", s.requireAuth(s.handleDeleteSkill))

	s.mux.HandleFunc("GET /api/library/personas", s.requireAuth(s.handleListPersonas))
	s.mux.HandleFunc("POST /api/library/personas", s.requireAuth(s.handleSavePersona))
	s.mux.HandleFunc("PUT /api/library/personas/{personaId}", s.requireAuth(s.handleSavePersona))
	s.mux.HandleFunc("DELETE /api/library/personas/{personaId}", s.requireAuth(s.handleDeletePersona))

	s.mux.HandleFunc("GET /api/library/skills", s.requireAuth(s.handleListSkills))
	s.mux.HandleFunc("POST /api/library/skills", s.requireAuth(s.handleSaveSkill))
	s.mux.HandleFunc("PUT /api/library/skills/{skillId}", s.requireAuth(s.handleSaveSkill))
	s.mux.HandleFunc("DELETE /api/library/skills/{skillId}", s.requireAuth(s.handleDeleteSkill))

	s.mux.HandleFunc("POST /api/devices/pair-token", s.requireAuth(s.handleCreatePairToken))
	s.mux.HandleFunc("POST /api/devices/pair", s.handlePairDeviceExchange) // called by `teefd pair`
	s.mux.HandleFunc("GET /api/devices", s.requireAuth(s.handleListDevices))
	s.mux.HandleFunc("GET /api/devices/{id}/files", s.requireAuth(s.handleListDeviceFiles))
	s.mux.HandleFunc("GET /api/devices/{id}/files/raw", s.requireAuth(s.handleDeviceImage))
	s.mux.HandleFunc("POST /api/devices", s.requireAuth(s.handleCreateManualDevice))
	s.mux.HandleFunc("DELETE /api/devices/{id}", s.requireAuth(s.handleDeleteDevice))
	s.mux.HandleFunc("POST /api/devices/{id}/status", s.requireAuth(s.handleToggleDeviceStatus))
	s.mux.HandleFunc("POST /api/devices/{id}/directories", s.requireAuth(s.handleAddDeviceDirectory))
	s.mux.HandleFunc("POST /api/workspaces/{id}/mounts/toggle", s.requireAuth(s.handleToggleMount))

	// WebSockets
	s.mux.HandleFunc("GET /ws/workspaces/{id}", s.requireAuth(s.handleBrowserWS))
	s.mux.HandleFunc("GET /ws/device", s.handleDeviceWS)

	// Embedded/static frontend SPA
	s.mux.Handle("/", s.spaHandler())
}

func uid(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func (s *Server) broadcastScopedSnapshot(wsID string) {
	if wsID == "" {
		return
	}
	if snap, err := s.store.SnapshotForWorkspace(wsID); err == nil {
		s.hub.Broadcast(wsID, protocol.EventSnapshot, snap)
	}
}

func (s *Server) broadcastAllScoped(eventType string) {
	s.hub.BroadcastScoped(eventType, func(wsID string) (any, bool) {
		snap, err := s.store.SnapshotForWorkspace(wsID)
		if err != nil {
			return nil, false
		}
		return snap, true
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "simMode": s.cfg.SimMode})
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	if wsID == "" {
		wsID = s.store.Snapshot().DefaultWorkspaceID()
	}
	if wsID == "" {
		writeJSON(w, http.StatusOK, s.store.Snapshot())
		return
	}
	snap, err := s.store.SnapshotForWorkspace(wsID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleResetPresets(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.PathValue("id"))
	if wsID == "" {
		wsID = strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	}
	if wsID != "" {
		snap, err := s.store.ResetPresetsForWorkspace(wsID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
			return
		}
		s.hub.Broadcast(wsID, protocol.EventSnapshot, snap)
		writeJSON(w, http.StatusOK, snap)
		return
	}
	full := s.store.ResetPresets(s.cfg.SimMode)
	s.broadcastAllScoped(protocol.EventSnapshot)
	if defWS := full.DefaultWorkspaceID(); defWS != "" {
		if scoped, err := s.store.SnapshotForWorkspace(defWS); err == nil {
			writeJSON(w, http.StatusOK, scoped)
			return
		}
	}
	writeJSON(w, http.StatusOK, full)
}

// --- Workspaces ---

func (s *Server) handleListWorkspaces(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.WorkspaceSummaries())
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name          string `json:"name"`
		StarterTeamID string `json:"starterTeamId"`
		ActiveTeamID  string `json:"activeTeamId"`
	}
	_ = decodeJSON(r, &body)
	starterID := strings.TrimSpace(body.StarterTeamID)
	if starterID == "" {
		starterID = strings.TrimSpace(body.ActiveTeamID)
	}
	board := store.CreateBlankBoard(body.Name, "")
	_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		if starterID != "" {
			for _, t := range snap.Teams {
				if t.ID == starterID {
					cp := domain.CloneTeam(t)
					cp.ID = uid("team")
					cp.ShortID = ""
					cp.AllowedWorkspaceIDs = []string{board.ID}
					for i := range cp.Members {
						cp.Members[i].ID = uid("mem")
					}
					snap.Teams = append(snap.Teams, cp)
					board.ActiveTeamID = cp.ID
					break
				}
			}
		}
		snap.Boards = append(snap.Boards, board)
		return nil
	})
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusCreated, board)
}

func (s *Server) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	board, ok := s.store.GetBoard(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (s *Server) handleAvatarRings(w http.ResponseWriter, r *http.Request) {
	seed := r.URL.Query().Get("seed")
	svg, err := avatar.RingsSVG(seed)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(svg))
}

func (s *Server) handlePatchWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name              *string               `json:"name"`
		Subtitle          *string               `json:"subtitle"`
		Logo              *string               `json:"logo"`
		Archived          *bool                 `json:"archived"`
		Viewport          *domain.ViewportState `json:"viewport"`
		SimulationRunning *bool                 `json:"simulationRunning"`
		Board             *domain.Board         `json:"board"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	metaChanged := body.Name != nil || body.Subtitle != nil || body.Logo != nil || body.Archived != nil
	var updated domain.Board
	found := false
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		for i := range snap.Boards {
			if snap.Boards[i].ID != id {
				continue
			}
			b := &snap.Boards[i]
			if body.Board != nil {
				prevActiveTeamID := b.ActiveTeamID
				*b = *body.Board
				b.ID = id
				for ai := range b.Attachments {
					b.Attachments[ai].WorkspaceID = id
				}
				for gi := range b.ArchivedGoals {
					for ai := range b.ArchivedGoals[gi].Attachments {
						b.ArchivedGoals[gi].Attachments[ai].WorkspaceID = id
					}
				}
				if b.ActiveTeamID != "" && !snap.TeamAllowedIn(b.ActiveTeamID, id) {
					if snap.TeamAllowedIn(prevActiveTeamID, id) {
						b.ActiveTeamID = prevActiveTeamID
					} else {
						b.ActiveTeamID = ""
					}
				}
			}
			if body.Name != nil {
				if trimmed := strings.TrimSpace(*body.Name); trimmed != "" {
					b.Name = trimmed
				}
			}
			if body.Subtitle != nil {
				b.Subtitle = strings.TrimSpace(*body.Subtitle)
			}
			if body.Logo != nil {
				b.Logo = strings.TrimSpace(*body.Logo)
			}
			if body.Archived != nil {
				b.Archived = *body.Archived
			}
			if body.Viewport != nil {
				b.Viewport = *body.Viewport
			}
			if body.SimulationRunning != nil {
				b.SimulationRunning = *body.SimulationRunning
			}
			b.UpdatedAt = "Just now"
			updated = *b
			found = true
			break
		}
		if !found {
			return fmt.Errorf("workspace not found")
		}
		// Ensure at least one non-archived workspace remains active
		if body.Archived != nil && *body.Archived {
			hasActive := false
			for _, b := range snap.Boards {
				if !b.Archived {
					hasActive = true
					break
				}
			}
			if !hasActive {
				snap.Boards = append(snap.Boards, store.CreateBlankBoard("Main Workspace", ""))
			}
		}
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	if metaChanged {
		s.broadcastAllScoped(protocol.EventSnapshot)
	} else {
		s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	}
	scopedSnap, _ := s.store.SnapshotForWorkspace(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"board":    updated,
		"snapshot": scopedSnap,
	})
}

func (s *Server) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var livePods []domain.CanvasNode
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		if len(snap.Boards) <= 1 {
			return &apiError{status: http.StatusBadRequest, msg: "cannot delete last workspace"}
		}
		removed := false
		next := make([]domain.Board, 0, len(snap.Boards))
		for _, b := range snap.Boards {
			if b.ID == id {
				removed = true
				livePods = orchestrator.ActivePods(b.Nodes)
				continue
			}
			next = append(next, b)
		}
		if !removed {
			return &apiError{status: http.StatusNotFound, msg: "workspace not found"}
		}
		snap.Boards = next
		snap.RemoveWorkspaceFromTeams(id)
		nextPersonas := make([]domain.PersonaProfile, 0, len(snap.Personas))
		for _, p := range snap.Personas {
			if p.WorkspaceID != id {
				nextPersonas = append(nextPersonas, p)
			}
		}
		snap.Personas = nextPersonas
		nextSkills := make([]domain.Skill, 0, len(snap.Skills))
		for _, sk := range snap.Skills {
			if sk.WorkspaceID != id {
				nextSkills = append(nextSkills, sk)
			}
		}
		snap.Skills = nextSkills
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			writeJSON(w, ae.status, map[string]any{"error": ae.msg})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	// Stop pods that were still working in the deleted workspace.
	for _, pod := range livePods {
		s.scheduler.CancelPod(id, pod, "Workspace deleted")
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func foreignNodeExists(snap *domain.WorkspaceSnapshot, wsID string, nodeIDs map[string]bool) bool {
	if len(nodeIDs) == 0 {
		return false
	}
	for _, b := range snap.Boards {
		if b.ID == wsID {
			continue
		}
		for _, n := range b.Nodes {
			if nodeIDs[n.ID] {
				return true
			}
		}
	}
	return false
}

func (s *Server) handleBatchNodes(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	patchByID := make(map[string]domain.CanvasNode, len(body.Nodes))
	wantIDs := make(map[string]bool, len(body.Nodes))
	// A node that sends "title" sets it, even to "" (clearing an image caption); a node
	// that leaves it out keeps its title.
	sendsTitle := make(map[string]bool, len(body.Nodes))
	for _, raw := range body.Nodes {
		var n domain.CanvasNode
		var keys map[string]json.RawMessage
		if json.Unmarshal(raw, &n) != nil || json.Unmarshal(raw, &keys) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
			return
		}
		patchByID[n.ID] = n
		wantIDs[n.ID] = true
		_, sendsTitle[n.ID] = keys["title"]
	}
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		if foreignNodeExists(snap, id, wantIDs) {
			return store.ErrNotFound
		}
		for i := range b.Nodes {
			if p, ok := patchByID[b.Nodes[i].ID]; ok {
				b.Nodes[i].X = p.X
				b.Nodes[i].Y = p.Y
				if p.Width > 0 {
					b.Nodes[i].Width = p.Width
				}
				if p.Height > 0 {
					b.Nodes[i].Height = p.Height
				}
				if p.ZIndex > 0 {
					b.Nodes[i].ZIndex = p.ZIndex
				}
				if p.Text != "" {
					b.Nodes[i].Text = p.Text
				}
				if p.Title != "" || sendsTitle[p.ID] {
					b.Nodes[i].Title = p.Title
				}
				if p.Color != "" {
					b.Nodes[i].Color = p.Color
				}
				if p.Tone != "" {
					b.Nodes[i].Tone = p.Tone
				}
			}
		}
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or node not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleCreateOperatorNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Type     string  `json:"type"`
		X        float64 `json:"x"`
		Y        float64 `json:"y"`
		DeviceID string  `json:"deviceId"`
		FilePath string  `json:"filePath"`
		Title    string  `json:"title"`
		Width    float64 `json:"width"`
		Height   float64 `json:"height"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	if body.Type != "sticky" && body.Type != "frame" && body.Type != "memory" && body.Type != "image" && body.Type != "media" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "operators can only create sticky, frame, memory, media, or image nodes"})
		return
	}
	if body.Type == "image" || body.Type == "media" {
		if msg := s.validateMediaNode(body.DeviceID, body.FilePath, body.Type == "image"); msg != "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg})
			return
		}
	}
	var created domain.CanvasNode
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		maxZ, frames := 10, 0
		for _, n := range b.Nodes {
			if n.Type == "frame" {
				frames++
			} else if n.ZIndex > maxZ {
				maxZ = n.ZIndex
			}
		}
		switch body.Type {
		case "frame":
			created = domain.CanvasNode{
				ID: uid("frame"), Type: "frame", Title: fmt.Sprintf("Phase %d Zone", frames+1),
				PhaseLabel: fmt.Sprintf("%02d", frames+1), Tone: "neutral", CreatedBy: "operator",
				X: body.X, Y: body.Y, Width: 440, Height: 480, ZIndex: 1,
			}
		case "image", "media":
			iw, ih := body.Width, body.Height
			if iw <= 0 || ih <= 0 {
				iw, ih = domain.MediaNodeWidth, domain.MediaNodeHeight
			}
			created = domain.CanvasNode{
				ID: uid("media"), Type: "media", MediaKind: domain.MediaTypeForPath(body.FilePath).Kind,
				Title: strings.TrimSpace(body.Title), CreatedBy: "operator",
				DeviceID: body.DeviceID, FilePath: body.FilePath,
				X: body.X, Y: body.Y, Width: iw, Height: ih, ZIndex: maxZ + 1,
			}
		case "memory":
			created = domain.CanvasNode{
				ID: uid("memory"), Type: "memory", Title: "Shared Team Memory", CreatedBy: "operator",
				X: body.X, Y: body.Y, Width: 356, Height: 260, ZIndex: maxZ + 1,
				Entries: []domain.MemoryEntry{{
					ID: uid("mem"), Category: "Convention", Source: "Operator", UpdatedAt: "Just now",
					Text: "Pin decisions or rules here so the Orchestrator and every team member honor them.",
				}},
			}
		default:
			created = domain.CanvasNode{
				ID: uid("sticky"), Type: "sticky", Color: "butter", Author: "Operator", CreatedBy: "operator",
				Text: "Double-click to leave a spatial note for your workspace…",
				X:    body.X, Y: body.Y, Width: 220, Height: 132, ZIndex: maxZ + 2,
			}
		}
		b.Nodes = append(b.Nodes, created)
		b.AssignShortIDs()
		created = b.Nodes[len(b.Nodes)-1]
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusCreated, map[string]any{"node": created, "board": updated})
}

func (s *Server) handleDeleteOperatorNodes(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	del := make(map[string]bool, len(body.IDs))
	for _, nid := range body.IDs {
		del[nid] = true
	}
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		if foreignNodeExists(snap, id, del) {
			return store.ErrNotFound
		}
		next := make([]domain.CanvasNode, 0, len(b.Nodes))
		removed := make(map[string]bool)
		for _, n := range b.Nodes {
			if del[n.ID] && (n.Type == "sticky" || n.Type == "frame" || n.Type == "memory" || n.Type == "image" || n.Type == "media") {
				removed[n.ID] = true
				continue
			}
			next = append(next, n)
		}
		b.Nodes = next
		var edges []domain.CanvasEdge
		for _, e := range b.Edges {
			if !removed[e.SourceID] && !removed[e.TargetID] {
				edges = append(edges, e)
			}
		}
		b.Edges = edges
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or node not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeDelete, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListGoals(w http.ResponseWriter, r *http.Request) {
	goals, err := s.store.ListGoalsForWorkspace(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, goals)
}

func (s *Server) handleGetGoal(w http.ResponseWriter, r *http.Request) {
	g, ok := s.store.GetGoalForWorkspace(r.PathValue("id"), r.PathValue("goalId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "goal not found"})
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleListPods(w http.ResponseWriter, r *http.Request) {
	pods, err := s.store.ListPodsForWorkspace(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, pods)
}

func (s *Server) handleGetPod(w http.ResponseWriter, r *http.Request) {
	p, ok := s.store.GetPodForWorkspace(r.PathValue("id"), r.PathValue("podId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "pod not found"})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleListOutputs(w http.ResponseWriter, r *http.Request) {
	outputs, err := s.store.ListOutputsForWorkspace(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, outputs)
}

func (s *Server) handleGetOutput(w http.ResponseWriter, r *http.Request) {
	o, ok := s.store.GetOutputForWorkspace(r.PathValue("id"), r.PathValue("outputId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "output not found"})
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) handleListMemory(w http.ResponseWriter, r *http.Request) {
	mem, err := s.store.ListMemoryForWorkspace(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, mem)
}

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	m, ok := s.store.GetMemoryForWorkspace(r.PathValue("id"), r.PathValue("nodeId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "memory node not found"})
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleAddMemoryEntry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		MemoryNodeID string `json:"memoryNodeId"`
		Text         string `json:"text"`
		Category     string `json:"category"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "text required"})
		return
	}
	if body.Category == "" {
		body.Category = "Decision"
	}
	memNodeID := strings.TrimSpace(body.MemoryNodeID)
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		entry := domain.MemoryEntry{ID: uid("mem"), Category: body.Category, Text: strings.TrimSpace(body.Text), Source: "Operator", UpdatedAt: "Just now"}
		targetIdx := -1
		for i, n := range b.Nodes {
			if n.Type == "memory" && (memNodeID == "" || n.ID == memNodeID || (n.ShortID != "" && strings.EqualFold(n.ShortID, memNodeID))) {
				targetIdx = i
				break
			}
		}
		if targetIdx == -1 {
			if memNodeID != "" {
				return store.ErrNotFound
			}
			b.Nodes = append(b.Nodes, domain.CanvasNode{
				ID: uid("memory"), Type: "memory", Title: "Shared Team Memory", CreatedBy: "operator",
				X: 100, Y: 100, Width: 356, Height: 260, ZIndex: 12, Entries: []domain.MemoryEntry{entry},
			})
		} else {
			b.Nodes[targetIdx].Entries = append([]domain.MemoryEntry{entry}, b.Nodes[targetIdx].Entries...)
		}
		b.Activities = append([]domain.ActivityItem{{
			ID: uid("act"), Actor: "Operator", Action: "pinned entry to Shared Team Memory",
			Detail: entry.Text, Timestamp: "Just now", Kind: "memory",
		}}, b.Activities...)
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or memory node not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteMemoryEntry(w http.ResponseWriter, r *http.Request) {
	id, nodeID, entryID := r.PathValue("id"), r.PathValue("nodeId"), r.PathValue("entryId")
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		nodeFound := false
		entryFound := false
		for i := range b.Nodes {
			if b.Nodes[i].Type == "memory" && (b.Nodes[i].ID == nodeID || (b.Nodes[i].ShortID != "" && strings.EqualFold(b.Nodes[i].ShortID, nodeID))) {
				nodeFound = true
				next := make([]domain.MemoryEntry, 0, len(b.Nodes[i].Entries))
				for _, e := range b.Nodes[i].Entries {
					if e.ID == entryID || (e.ShortID != "" && strings.EqualFold(e.ShortID, entryID)) {
						entryFound = true
						continue
					}
					next = append(next, e)
				}
				b.Nodes[i].Entries = next
				break
			}
		}
		if !nodeFound || !entryFound {
			return store.ErrNotFound
		}
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "memory entry not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleTidyWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		*b = orchestrator.AutoTidy(*b)
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleExportWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	snap, err := s.store.SnapshotForWorkspace(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	board, ok := s.store.GetBoard(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": 5,
		"board":         board,
		"devices":       snap.Devices,
		"teams":         snap.Teams,
		"personas":      snap.Personas,
		"skills":        snap.Skills,
	})
}

func (s *Server) handleImportWorkspace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Board    *domain.Board           `json:"board"`
		Teams    []domain.AgentTeam      `json:"teams"`
		Personas []domain.PersonaProfile `json:"personas"`
		Skills   []domain.Skill          `json:"skills"`
		Devices  []domain.ClientDevice   `json:"devices"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Board == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid workspace bundle"})
		return
	}
	imported := *body.Board
	imported.ID = uid("board-imp")
	imported.UpdatedAt = "Just now"
	for i := range imported.Attachments {
		imported.Attachments[i].WorkspaceID = imported.ID
	}
	for i := range imported.ArchivedGoals {
		for j := range imported.ArchivedGoals[i].Attachments {
			imported.ArchivedGoals[i].Attachments[j].WorkspaceID = imported.ID
		}
	}
	_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		// Custom skills and personas get fresh IDs, so every reference to them is remapped below.
		skillIDs := make(map[string]string, len(body.Skills))
		for _, sk := range body.Skills {
			if sk.IsPreset && sk.WorkspaceID == "" {
				continue
			}
			cp := domain.CloneSkill(sk)
			cp.ID = uid("skill")
			cp.ShortID = ""
			cp.WorkspaceID = imported.ID
			cp.IsPreset = false
			if sk.ID != "" {
				skillIDs[sk.ID] = cp.ID
			}
			snap.Skills = append(snap.Skills, cp)
		}
		personaIDs := make(map[string]string, len(body.Personas))
		for _, p := range body.Personas {
			if p.IsPreset && p.WorkspaceID == "" {
				continue
			}
			cp := domain.ClonePersona(p)
			cp.ID = uid("persona")
			cp.ShortID = ""
			cp.WorkspaceID = imported.ID
			cp.IsPreset = false
			remapIDs(cp.RecommendedSkillIDs, skillIDs)
			if p.ID != "" {
				personaIDs[p.ID] = cp.ID
			}
			snap.Personas = append(snap.Personas, cp)
		}
		idMap := make(map[string]string, len(body.Teams))
		for _, t := range body.Teams {
			cp := domain.CloneTeam(t)
			oldID := t.ID
			cp.ID = uid("team")
			cp.ShortID = ""
			cp.WorkspaceID = ""
			cp.AllowedWorkspaceIDs = []string{imported.ID}
			if oldID != "" {
				idMap[oldID] = cp.ID
			}
			for i := range cp.Members {
				cp.Members[i].PersonaID = remapID(cp.Members[i].PersonaID, personaIDs)
				remapIDs(cp.Members[i].SkillIDs, skillIDs)
			}
			snap.Teams = append(snap.Teams, cp)
		}
		remapPod := func(n *domain.CanvasNode) {
			n.PersonaID = remapID(n.PersonaID, personaIDs)
			remapIDs(n.EquippedSkillIDs, skillIDs)
		}
		for i := range imported.Nodes {
			remapPod(&imported.Nodes[i])
		}
		for i := range imported.ArchivedGoals {
			for j := range imported.ArchivedGoals[i].Tasks {
				remapPod(&imported.ArchivedGoals[i].Tasks[j])
			}
		}
		if imported.ActiveTeamID != "" {
			if mapped, ok := idMap[imported.ActiveTeamID]; ok {
				imported.ActiveTeamID = mapped
			} else {
				imported.ActiveTeamID = ""
			}
		}
		imported.Normalize()
		snap.Boards = append(snap.Boards, imported)
		return nil
	})
	s.broadcastAllScoped(protocol.EventSnapshot)
	scopedSnap, _ := s.store.SnapshotForWorkspace(imported.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"board": imported, "snapshot": scopedSnap})
}

// remapID returns the new ID for a remapped id, or id unchanged.
func remapID(id string, m map[string]string) string {
	if v, ok := m[id]; ok {
		return v
	}
	return id
}

func remapIDs(ids []string, m map[string]string) {
	for i, id := range ids {
		ids[i] = remapID(id, m)
	}
}

// --- Orchestrator & Goal Lifecycle ---

func (s *Server) handleOrchestratorMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Text               string   `json:"text"`
		ReplyToMessageID   string   `json:"reply_to_message_id"`
		ReplyToCamel       string   `json:"replyToMessageId"`
		GoalID             string   `json:"goal_id"`
		GoalIDCamel        string   `json:"goalId"`
		AttachmentIDs      []string `json:"attachmentIds"`
		AttachmentIDsSnake []string `json:"attachment_ids"`
	}
	if err := decodeJSON(r, &body); err != nil || (strings.TrimSpace(body.Text) == "" && len(body.AttachmentIDs) == 0 && len(body.AttachmentIDsSnake) == 0) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "message text required"})
		return
	}
	replyTo := body.ReplyToMessageID
	if replyTo == "" {
		replyTo = body.ReplyToCamel
	}
	goalID := body.GoalID
	if goalID == "" {
		goalID = body.GoalIDCamel
	}
	attIDs := body.AttachmentIDs
	if len(attIDs) == 0 {
		attIDs = body.AttachmentIDsSnake
	}

	// Validate explicit goalId and attachmentIds belong strictly to this workspace before mutating.
	wsBoard, wsOK := s.store.GetBoard(id)
	if !wsOK {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	if goalID != "" {
		resolvedGoal := ""
		for _, n := range wsBoard.Nodes {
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
	if len(attIDs) > 0 {
		resolvedAtts := make([]string, 0, len(attIDs))
		for _, aid := range attIDs {
			trimmed := strings.TrimSpace(aid)
			if trimmed == "" {
				continue
			}
			att, found := s.store.GetAttachmentForWorkspace(id, trimmed)
			if !found {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "attachment not found in workspace"})
				return
			}
			resolvedAtts = append(resolvedAtts, att.ID)
		}
		attIDs = resolvedAtts
	}

	var result orchestrator.Result
	var aiBackend string
	if !s.cfg.SimMode {
		// 1. Immediately persist the Operator's message and mark Orchestrator thinking so UI updates
		//    instantly and survives browser refreshes/disconnects without interrupting the AI turn.
		opMsgID := uid("chat")
		trimmedText := strings.TrimSpace(body.Text)
		if trimmedText == "" && len(attIDs) > 0 {
			trimmedText = fmt.Sprintf("Attached %d file(s).", len(attIDs))
		}
		prevChatLen := 0
		prevThinking := false
		var steerPods []domain.CanvasNode
		var steerAtts []domain.Attachment
		updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			// Record history length BEFORE appending opMsg so the AI prompt doesn't duplicate LATEST OPERATOR MESSAGE
			prevChatLen = len(b.ChatMessages)
			prevThinking = b.OrchestratorThinking

			opCat := "standalone"
			if replyTo != "" {
				opCat = "inquiry"
			}
			// File the message under a goal only when the Operator sent it from that goal
			// (thread or filter), never under whichever goal is first on the board.
			var ctxGoalID, ctxGoalTitle string
			for _, n := range b.Nodes {
				if goalID != "" && n.Type == "goal" && n.ID == goalID {
					ctxGoalID = n.ID
					ctxGoalTitle = n.Title
					if opCat != "inquiry" {
						opCat = "goal"
					}
					break
				}
			}
			opMsg := domain.ChatMessage{
				ID:              opMsgID,
				Sender:          "operator",
				Text:            trimmedText,
				Timestamp:       "Just now",
				Category:        opCat,
				GoalID:          ctxGoalID,
				GoalTitle:       ctxGoalTitle,
				ParentMessageID: replyTo,
				AttachmentIDs:   attIDs,
			}
			// Link (and steer) only for an explicit goal_id; otherwise the orchestrator links
			// the files when it creates the goal the message asks for.
			if len(attIDs) > 0 && goalID != "" {
				// Only attachments not already linked to a goal are new context for its running pods.
				fresh := make(map[string]bool, len(attIDs))
				for _, a := range b.Attachments {
					if a.GoalID == "" {
						fresh[a.ID] = true
					}
				}
				orchestrator.LinkAttachmentsToGoal(b, attIDs, goalID, opMsgID)
				for _, a := range b.Attachments {
					if fresh[a.ID] && a.GoalID == goalID {
						steerAtts = append(steerAtts, a)
					}
				}
				steerPods = activePodsForGoal(b, goalID)
			}
			b.ChatMessages = append(b.ChatMessages, opMsg)
			b.OrchestratorThinking = true
			b.OrchestratorThinkingSteps = []string{
				time.Now().Format("15:04:05") + " · Received message — inspecting workspace state…",
			}
			b.UpdatedAt = "Just now"
			return nil
		})
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
			return
		}

		s.thinkingMu.Lock()
		s.thinkingCount[id]++
		s.thinkingMu.Unlock()

		s.hub.Broadcast(id, protocol.EventChatMessage, updated)

		// Mid-flight attachments: forward references and extracted text to the goal's running pods.
		if len(steerAtts) > 0 {
			directive := attachmentDirective(steerAtts)
			for _, pod := range steerPods {
				s.scheduler.SteerPod(id, pod, directive)
			}
		}

		boardBefore := updated
		boardBefore.ChatMessages = append([]domain.ChatMessage(nil), updated.ChatMessages[:prevChatLen]...)
		boardBefore.OrchestratorThinking = prevThinking
		snapBefore, _ := s.store.SnapshotForWorkspace(id)

		// 2. Run Orchestrator AI in a detached background context (never cancelled by browser refresh!)
		go s.runDetachedOrchestratorTurn(id, opMsgID, trimmedText, replyTo, goalID, attIDs, boardBefore, snapBefore)

		writeJSON(w, http.StatusOK, map[string]any{
			"board":   updated,
			"teams":   snapBefore.Teams,
			"pending": true,
		})
		return
	}

	msgText := strings.TrimSpace(body.Text)
	if msgText == "" && len(attIDs) > 0 {
		msgText = fmt.Sprintf("Attached %d file(s).", len(attIDs))
	}
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		result = orchestrator.ProcessMessage(*b, msgText, snap.TeamsForWorkspace(id), snap.PersonasForWorkspace(id), snap.SkillsForWorkspace(id), snap.Devices, orchestrator.Options{
			ReplyToMessageID: replyTo,
			GoalID:           goalID,
			SimMode:          s.cfg.SimMode,
			AttachmentIDs:    attIDs,
		})
		*b = result.Board
		if result.UpdatedTeams != nil {
			snap.ReplaceTeams(result.UpdatedTeams)
		}
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	updated = s.applyOrchestratorSideEffects(id, updated, result)
	wsTeams, _ := s.store.TeamsForWorkspace(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"board":       updated,
		"teams":       wsTeams,
		"focusNodeId": result.FocusNodeID,
		"aiBackend":   aiBackend,
		"toast": map[string]any{
			"title":  result.ToastTitle,
			"detail": result.ToastDetail,
			"tone":   result.ToastTone,
		},
	})
}

func (s *Server) pushOrchestratorThinkingStep(wsID, step string, replaceLast bool) string {
	entry := time.Now().Format("15:04:05") + " · " + step
	updated, err := s.store.MutateBoard(wsID, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		if !b.OrchestratorThinking {
			return nil
		}
		if replaceLast && len(b.OrchestratorThinkingSteps) > 0 {
			b.OrchestratorThinkingSteps[len(b.OrchestratorThinkingSteps)-1] = entry
		} else {
			b.OrchestratorThinkingSteps = append(b.OrchestratorThinkingSteps, entry)
			if len(b.OrchestratorThinkingSteps) > 18 {
				b.OrchestratorThinkingSteps = b.OrchestratorThinkingSteps[len(b.OrchestratorThinkingSteps)-18:]
			}
		}
		return nil
	})
	if err == nil {
		s.hub.Broadcast(wsID, protocol.EventChatMessage, updated)
	}
	return entry
}

func (s *Server) runDetachedOrchestratorTurn(
	wsID, opMsgID, text, replyTo, goalID string,
	attIDs []string,
	boardSnap domain.Board,
	fullSnap domain.WorkspaceSnapshot,
) {
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()

	var trace []string
	recordStep := func(step string, replaceLast bool) {
		entry := s.pushOrchestratorThinkingStep(wsID, step, replaceLast)
		if replaceLast && len(trace) > 0 {
			trace[len(trace)-1] = entry
		} else {
			trace = append(trace, entry)
		}
	}

	// 1. Report live canvas & device telemetry scan
	goalCount, podCount, runningPods, donePods, onlineDevs := 0, 0, 0, 0, 0
	for _, n := range boardSnap.Nodes {
		if n.Type == "goal" {
			goalCount++
		} else if n.Type == "agent" {
			podCount++
			if n.Status == "running" || n.Status == "revising" || n.Status == "stuck" {
				runningPods++
			} else if n.Status == "done" || n.Status == "approved" {
				donePods++
			}
		}
	}
	for _, d := range fullSnap.Devices {
		if d.Status == "online" {
			onlineDevs++
		}
	}
	recordStep(fmt.Sprintf("Scanned canvas (%d goal(s), %d pod(s): %d active, %d done; %d online device(s))",
		goalCount, podCount, runningPods, donePods, onlineDevs), false)

	// 2. Fetch any @device>/path referenced files with per-file live progress
	settings := s.store.GetSettings()
	refFiles := s.fetchReferencedFiles(ctx, text, fullSnap.Devices, func(msg string) {
		recordStep(msg, false)
	})

	// 3. Consult Orchestrator AI backend with periodic live elapsed updates
	backendLabel := orchestrator.DescribeBackend(settings.Orchestrator, fullSnap.Devices)
	recordStep("Consulting Orchestrator AI ("+backendLabel+")…", false)

	startedAt := time.Now()
	thinkDone := make(chan struct{})
	go func() {
		phases := []string{
			"Analyzing team roster, pod telemetry & canvas state",
			"Evaluating goals, dependencies & file scope",
			"Synthesizing response and workspace action",
			"Waiting for " + backendLabel,
		}
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		tickIdx := 0
		for {
			select {
			case <-thinkDone:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				secs := int(time.Since(startedAt).Seconds())
				phase := phases[tickIdx%len(phases)]
				s.pushOrchestratorThinkingStep(wsID, fmt.Sprintf("%s… (%ds)", phase, secs), tickIdx > 0)
				tickIdx++
			}
		}
	}()

	decision, meta, thinkErr := orchestrator.Think(
		ctx,
		settings.Orchestrator,
		orchestrator.ThinkInput{
			Board:           boardSnap,
			UserText:        text,
			Teams:           fullSnap.TeamsForWorkspace(wsID),
			Personas:        fullSnap.PersonasForWorkspace(wsID),
			Skills:          fullSnap.SkillsForWorkspace(wsID),
			Devices:         fullSnap.Devices,
			ReferencedFiles: refFiles,
			Options: orchestrator.Options{
				ReplyToMessageID:      replyTo,
				GoalID:                goalID,
				SimMode:               false,
				SkipAppendOperatorMsg: true,
				OperatorMessageID:     opMsgID,
				AttachmentIDs:         attIDs,
			},
		},
		s.buildDeviceOrchestratorAsker(fullSnap.Devices),
	)
	close(thinkDone)

	if thinkErr == nil {
		elapsed := time.Since(startedAt).Round(100 * time.Millisecond)
		recordStep(fmt.Sprintf("Decided action=%s (%s) via %s in %s", decision.Action, decision.IntentTag, meta.Backend, elapsed), false)
	} else {
		recordStep(fmt.Sprintf("AI backend returned error: %v", thinkErr), false)
	}

	s.thinkingMu.Lock()
	if s.thinkingCount[wsID] > 0 {
		s.thinkingCount[wsID]--
	}
	stillThinking := s.thinkingCount[wsID] > 0
	s.thinkingMu.Unlock()

	var result orchestrator.Result
	updated, err := s.store.MutateBoard(wsID, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		opts := orchestrator.Options{
			ReplyToMessageID:      replyTo,
			GoalID:                goalID,
			SimMode:               false,
			SkipAppendOperatorMsg: true,
			OperatorMessageID:     opMsgID,
			AttachmentIDs:         attIDs,
		}
		prevMsgLen := len(b.ChatMessages)
		switch {
		case thinkErr == nil:
			log.Printf("[orchestrator] AI (%s) -> action=%s intent=%s", meta.Backend, decision.Action, decision.IntentTag)
			result = orchestrator.ApplyAIDecision(*b, text, decision, snap.TeamsForWorkspace(wsID), snap.PersonasForWorkspace(wsID), snap.SkillsForWorkspace(wsID), snap.Devices, opts)
			*b = result.Board
			if result.UpdatedTeams != nil {
				snap.ReplaceTeams(result.UpdatedTeams)
			}
		case errors.Is(thinkErr, orchestrator.ErrNoAIBackend):
			result = orchestrator.ProcessMessage(*b, text, snap.TeamsForWorkspace(wsID), snap.PersonasForWorkspace(wsID), snap.SkillsForWorkspace(wsID), snap.Devices, opts)
			*b = result.Board
			if result.UpdatedTeams != nil {
				snap.ReplaceTeams(result.UpdatedTeams)
			}
		default:
			log.Printf("[orchestrator] AI backend error: %v", thinkErr)
			errReply := domain.ChatMessage{
				ID:              uid("chat"),
				Sender:          "orchestrator",
				Category:        "standalone",
				ParentMessageID: replyTo,
				IntentTag:       "Error",
				Timestamp:       "Just now",
				Text:            fmt.Sprintf("Orchestrator AI encountered an error: %v\n\nCheck Settings → Orchestrator AI (or run Test Orchestrator AI) and retry.", thinkErr),
			}
			b.ChatMessages = append(b.ChatMessages, errReply)
			b.UpdatedAt = "Just now"
			result = orchestrator.Result{Board: *b}
		}
		if len(b.ChatMessages) > prevMsgLen {
			lastIdx := len(b.ChatMessages) - 1
			if b.ChatMessages[lastIdx].Sender == "orchestrator" {
				merged := append([]string{}, trace...)
				merged = append(merged, b.ChatMessages[lastIdx].ThinkingSteps...)
				b.ChatMessages[lastIdx].ThinkingSteps = merged
			}
		}
		b.OrchestratorThinking = stillThinking
		if !stillThinking {
			b.OrchestratorThinkingSteps = nil
		}
		return nil
	})
	if err != nil {
		return
	}
	_ = s.applyOrchestratorSideEffects(wsID, updated, result)
	if result.UpdatedTeams != nil {
		s.broadcastScopedSnapshot(wsID)
	}
}

func (s *Server) applyOrchestratorSideEffects(id string, updated domain.Board, result orchestrator.Result) domain.Board {
	// Dispatch live device commands to connected teefd daemons
	for _, pod := range result.DisbandPods {
		s.scheduler.CancelPod(id, pod, "Operator disbanded mid-flight")
	}
	s.cancelClosedGoalPods(id, result.ArchivedGoal)
	var undispatched []string
	for _, pod := range result.SpawnedPods {
		if ok := s.scheduler.DispatchPod(id, pod); !ok && !s.cfg.SimMode {
			undispatched = append(undispatched, pod.ID)
		}
	}
	if len(undispatched) > 0 {
		missed := make(map[string]bool, len(undispatched))
		for _, pid := range undispatched {
			missed[pid] = true
		}
		if nextBoard, mErr := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
			for i := range b.Nodes {
				if missed[b.Nodes[i].ID] {
					b.Nodes[i].Status = "paused"
					b.Nodes[i].WaitingOn = fmt.Sprintf("Waiting on device: %s (Offline)", b.Nodes[i].DeviceName)
					b.Nodes[i].TerminalLines = append(b.Nodes[i].TerminalLines, domain.TerminalLine{
						ID:   uid("tl"),
						Time: time.Now().Format("15:04:05"),
						Kind: "warn",
						Text: fmt.Sprintf("Device %s is not connected over WebSocket — run `teefd start` to execute this pod.", b.Nodes[i].DeviceName),
					})
				}
			}
			return nil
		}); mErr == nil {
			updated = nextBoard
		}
	}
	for _, pod := range result.SteeredPods {
		s.scheduler.SteerPod(id, pod, result.SteerText)
	}
	s.scheduler.EvaluateUnblocked(id)

	evType := protocol.EventChatMessage
	if result.ArchivedGoal != nil {
		evType = protocol.EventGoalArchived
	} else if len(result.DisbandPods) > 0 {
		evType = protocol.EventGoalDisbanded
	}
	s.hub.Broadcast(id, evType, updated)

	// Post Orchestrator updates & notices to Discord webhook if configured
	st := s.store.GetSettings()
	if len(updated.ChatMessages) > 0 {
		last := updated.ChatMessages[len(updated.ChatMessages)-1]
		if last.Sender == "orchestrator" && last.IntentTag != "Inquiry" && last.IntentTag != "Chat" && last.IntentTag != "Plan" && last.IntentTag != "Error" {
			kind := "steer"
			switch last.IntentTag {
			case "Goal", "Task":
				kind = "goal"
			case "Disband":
				kind = "disband"
			case "Archive":
				kind = "archive"
			case "Approval":
				kind = "gate"
			}
			notify.PostDiscordAsync(st.Discord, notify.DiscordNotice{
				EventKind:     kind,
				InstanceTitle: st.InstanceTitle,
				Workspace:     updated.Name,
				Actor:         "Orchestrator",
				Title:         fmt.Sprintf("[%s] %s", last.IntentTag, updated.Name),
				Description:   last.Text,
			})
		}
	}
	return updated
}

func (s *Server) fetchReferencedFiles(ctx context.Context, text string, devices []domain.ClientDevice, onStep func(string)) []orchestrator.ReferencedFileContext {
	mentions := orchestrator.ExtractDevicePathMentions(text, devices)
	if len(mentions) == 0 {
		return nil
	}
	if len(mentions) > 4 {
		mentions = mentions[:4]
	}
	out := make([]orchestrator.ReferencedFileContext, 0, len(mentions))
	for _, m := range mentions {
		if m.Device == nil {
			out = append(out, orchestrator.ReferencedFileContext{
				RawMention: m.Raw, DeviceName: m.DeviceHandle, Path: m.Path,
				Error: "device is not paired",
			})
			continue
		}
		if !s.hub.IsDeviceConnected(m.Device.ID) {
			out = append(out, orchestrator.ReferencedFileContext{
				RawMention: m.Raw, DeviceName: m.Device.Name, Path: m.Path,
				Error: "device is currently offline",
			})
			continue
		}
		if onStep != nil {
			onStep(fmt.Sprintf("Reading %s from %s…", path.Base(m.Path), m.Device.Name))
		}
		reqFrame, err := protocol.NewDeviceFrame(
			protocol.FrameReadFileReq, m.Device.ID, "", "", "",
			protocol.ReadFileReqPayload{Path: m.Path, MaxBytes: 64 * 1024},
		)
		if err != nil {
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		resp, rErr := s.hub.RequestDevice(reqCtx, m.Device.ID, reqFrame)
		cancel()
		if rErr != nil {
			if onStep != nil {
				onStep(fmt.Sprintf("Failed to read %s: %v", path.Base(m.Path), rErr))
			}
			out = append(out, orchestrator.ReferencedFileContext{
				RawMention: m.Raw, DeviceName: m.Device.Name, Path: m.Path,
				Error: rErr.Error(),
			})
			continue
		}
		var payload protocol.ReadFileResPayload
		if uErr := json.Unmarshal(resp.Payload, &payload); uErr != nil {
			continue
		}
		if onStep != nil {
			if payload.Error != "" {
				onStep(fmt.Sprintf("Could not read %s: %s", path.Base(m.Path), payload.Error))
			} else if payload.IsDir {
				onStep(fmt.Sprintf("Listed directory %s from %s", path.Base(m.Path), m.Device.Name))
			} else {
				onStep(fmt.Sprintf("Loaded %s (%.1f KB)", path.Base(m.Path), float64(len(payload.Content))/1024.0))
			}
		}
		out = append(out, orchestrator.ReferencedFileContext{
			RawMention: m.Raw,
			DeviceName: m.Device.Name,
			Path:       m.Path,
			IsDir:      payload.IsDir,
			Content:    payload.Content,
			Truncated:  payload.Truncated,
			Error:      payload.Error,
		})
	}
	return out
}

func (s *Server) buildDeviceOrchestratorAsker(devices []domain.ClientDevice) orchestrator.DeviceAskFunc {
	return func(ctx context.Context, req protocol.OrchestratorAskReqPayload) (protocol.OrchestratorAskResPayload, string, error) {
		var chosen *domain.ClientDevice
		wantCLI := strings.TrimSpace(req.CliRuntime)
		for i := range devices {
			d := devices[i]
			if !s.hub.IsDeviceConnected(d.ID) {
				continue
			}
			hasAI := false
			matchesWant := wantCLI == "" || strings.EqualFold(wantCLI, "auto")
			for _, cli := range d.InstalledClis {
				if !strings.EqualFold(cli, "QA Runner") {
					hasAI = true
				}
				if wantCLI != "" && strings.EqualFold(cli, wantCLI) {
					matchesWant = true
				}
			}
			if !hasAI {
				continue
			}
			if matchesWant {
				copyDev := d
				chosen = &copyDev
				break
			}
			if chosen == nil {
				copyDev := d
				chosen = &copyDev
			}
		}
		if chosen == nil {
			return protocol.OrchestratorAskResPayload{}, "", orchestrator.ErrNoAIBackend
		}
		reqFrame, err := protocol.NewDeviceFrame(protocol.FrameOrchestratorAskReq, chosen.ID, "", "", "", req)
		if err != nil {
			return protocol.OrchestratorAskResPayload{}, chosen.Name, err
		}
		resp, err := s.hub.RequestDevice(ctx, chosen.ID, reqFrame)
		if err != nil {
			return protocol.OrchestratorAskResPayload{}, chosen.Name, err
		}
		var payload protocol.OrchestratorAskResPayload
		if err := json.Unmarshal(resp.Payload, &payload); err != nil {
			return protocol.OrchestratorAskResPayload{}, chosen.Name, err
		}
		return payload, chosen.Name, nil
	}
}

func (s *Server) handleSuggestions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	snap, err := s.store.SnapshotForWorkspace(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	board, ok := s.store.GetBoard(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	wsTeams := snap.Teams
	var team *domain.AgentTeam
	for i := range wsTeams {
		if wsTeams[i].ID == board.ActiveTeamID {
			team = &wsTeams[i]
			break
		}
	}
	if team == nil && len(wsTeams) > 0 {
		team = &wsTeams[0]
	}
	resp := orchestrator.ComputeContextAwareSuggestions(board, team, snap.Personas, snap.Skills, snap.Devices, s.cfg.SimMode)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleApproveGoalPlan(w http.ResponseWriter, r *http.Request) {
	id, goalID := r.PathValue("id"), r.PathValue("goalId")
	var body struct {
		Tasks []domain.PlannedTask `json:"tasks"`
	}
	_ = decodeJSON(r, &body)

	var result orchestrator.Result
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		res, aErr := orchestrator.ApproveGoalPlan(*b, goalID, body.Tasks, snap.TeamsForWorkspace(id), snap.PersonasForWorkspace(id), snap.SkillsForWorkspace(id), snap.Devices, s.cfg.SimMode)
		if aErr != nil {
			return aErr
		}
		result = res
		*b = res.Board
		return nil
	})
	if err != nil {
		if errors.Is(err, orchestrator.ErrGoalNotInPlan) || errors.Is(err, orchestrator.ErrWorkstreamBusy) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		if errors.Is(err, orchestrator.ErrGoalNotFound) || errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}

	updated = s.applyOrchestratorSideEffects(id, updated, result)
	var goalNode *domain.CanvasNode
	for i := range updated.Nodes {
		if updated.Nodes[i].Type == "goal" && (updated.Nodes[i].ID == goalID || strings.EqualFold(updated.Nodes[i].ShortID, goalID)) {
			cp := updated.Nodes[i]
			goalNode = &cp
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"board":       updated,
		"goal":        goalNode,
		"spawnedPods": result.SpawnedPods,
	})
}

func (s *Server) handleRejectGoalPlan(w http.ResponseWriter, r *http.Request) {
	id, goalID := r.PathValue("id"), r.PathValue("goalId")
	var body struct {
		Note    string `json:"note"`
		Discard bool   `json:"discard"`
	}
	_ = decodeJSON(r, &body)

	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		next, rErr := orchestrator.RejectGoalPlan(*b, goalID, body.Note, body.Discard)
		if rErr != nil {
			return rErr
		}
		*b = next
		return nil
	})
	if err != nil {
		if errors.Is(err, orchestrator.ErrGoalNotInPlan) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, map[string]any{"board": updated})
}

func (s *Server) handleApproveCloseGoal(w http.ResponseWriter, r *http.Request) {
	id, goalID := r.PathValue("id"), r.PathValue("goalId")
	var archived *domain.ArchivedGoal
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		teamName := "Active Team"
		for _, t := range snap.TeamsForWorkspace(id) {
			if t.ID == b.ActiveTeamID {
				teamName = t.Name
				break
			}
		}
		next, arch, aErr := orchestrator.ApproveCloseReview(*b, goalID, teamName)
		if aErr != nil {
			return aErr
		}
		*b = next
		archived = arch
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	s.cancelClosedGoalPods(id, archived)
	s.hub.Broadcast(id, protocol.EventGoalArchived, updated)
	writeJSON(w, http.StatusOK, map[string]any{"board": updated, "archived": archived})
}

func (s *Server) handleRequestCloseChanges(w http.ResponseWriter, r *http.Request) {
	id, goalID := r.PathValue("id"), r.PathValue("goalId")
	var body struct {
		Note string `json:"note"`
	}
	_ = decodeJSON(r, &body)

	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		next, rErr := orchestrator.RequestCloseChanges(*b, goalID, body.Note)
		if rErr != nil {
			return rErr
		}
		*b = next
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, map[string]any{"board": updated})
}

func (s *Server) handleCloseGoal(w http.ResponseWriter, r *http.Request) {
	id, goalID := r.PathValue("id"), r.PathValue("goalId")
	var body struct {
		Approved bool `json:"approved"`
		Force    bool `json:"force"`
	}
	_ = decodeJSON(r, &body)

	var archived *domain.ArchivedGoal
	var pendingReview *domain.CloseReview
	needsApproval := false

	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		var goalNode *domain.CanvasNode
		for i := range b.Nodes {
			if b.Nodes[i].Type == "goal" && (b.Nodes[i].ID == goalID || strings.EqualFold(b.Nodes[i].ShortID, goalID)) {
				goalNode = &b.Nodes[i]
				break
			}
		}
		if goalNode == nil {
			return orchestrator.ErrGoalNotFound
		}
		realGoalID := goalNode.ID
		alreadyApproved := goalNode.CloseReview != nil && goalNode.CloseReview.Status == "approved"
		if !alreadyApproved && !body.Approved && !body.Force {
			rev, _ := orchestrator.BuildCloseReview(b, realGoalID)
			pendingReview = rev
			needsApproval = true
			return nil
		}
		teamName := "Active Team"
		for _, t := range snap.TeamsForWorkspace(id) {
			if t.ID == b.ActiveTeamID {
				teamName = t.Name
				break
			}
		}
		next, arch, aErr := orchestrator.ApproveCloseReview(*b, realGoalID, teamName)
		if aErr != nil {
			return aErr
		}
		*b = next
		archived = arch
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or goal not found"})
		return
	}
	if needsApproval {
		s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":       "close review requires operator approval before closing goal",
			"goalId":      goalID,
			"closeReview": pendingReview,
			"board":       updated,
		})
		return
	}
	s.cancelClosedGoalPods(id, archived)
	s.hub.Broadcast(id, protocol.EventGoalArchived, updated)
	writeJSON(w, http.StatusOK, map[string]any{"board": updated, "archived": archived})
}

func (s *Server) handleDisbandGoal(w http.ResponseWriter, r *http.Request) {
	id, goalID := r.PathValue("id"), r.PathValue("goalId")
	var disbanded []domain.CanvasNode
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		realID := ""
		for _, n := range b.Nodes {
			if n.Type == "goal" && (n.ID == goalID || (n.ShortID != "" && strings.EqualFold(n.ShortID, goalID))) {
				realID = n.ID
				break
			}
		}
		if realID == "" {
			return store.ErrNotFound
		}
		*b, _, disbanded, _, _ = orchestrator.DisbandGoal(*b, realID)
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or goal not found"})
		return
	}
	for _, pod := range disbanded {
		s.scheduler.CancelPod(id, pod, "Goal disbanded")
	}
	s.hub.Broadcast(id, protocol.EventGoalDisbanded, updated)
	writeJSON(w, http.StatusOK, map[string]any{"board": updated, "removedPods": len(disbanded)})
}

func (s *Server) handleDisbandTask(w http.ResponseWriter, r *http.Request) {
	id, agentID := r.PathValue("id"), r.PathValue("agentId")
	var removed *domain.CanvasNode
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		realID := ""
		for _, n := range b.Nodes {
			if n.Type == "agent" && (n.ID == agentID || (n.ShortID != "" && strings.EqualFold(n.ShortID, agentID))) {
				realID = n.ID
				break
			}
		}
		if realID == "" {
			return store.ErrNotFound
		}
		*b, removed, _ = orchestrator.DisbandTask(*b, realID)
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or task pod not found"})
		return
	}
	if removed != nil {
		s.scheduler.CancelPod(id, *removed, "Task disbanded")
	}
	s.hub.Broadcast(id, protocol.EventGoalDisbanded, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleReopenArchive(w http.ResponseWriter, r *http.Request) {
	id, archID := r.PathValue("id"), r.PathValue("archiveId")
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		found := false
		for _, a := range b.ArchivedGoals {
			if a.ID == archID {
				found = true
				break
			}
		}
		if !found {
			return store.ErrNotFound
		}
		*b = orchestrator.ReopenArchivedGoal(*b, archID)
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or archive not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

// --- Inbox Gates & Output Diffs ---

// gateApproved reports whether an inbox answer approves a plan or close gate. Only
// an explicit approval counts: the UI sends option labels such as "Reject plan" or
// "Request follow-up" as action "answer", and those must hold the gate.
func gateApproved(action, resolution string) bool {
	switch action {
	case "approve":
		return true
	case "deny":
		return false
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(resolution)), "approve")
}

// gateNote returns operator feedback for a held gate, dropping bare option labels.
func gateNote(item domain.InboxItem, resolution string) string {
	for _, opt := range item.Options {
		if strings.EqualFold(strings.TrimSpace(resolution), opt) {
			return ""
		}
	}
	return resolution
}

// cancelClosedGoalPods stops the device jobs of pods archived with a closed goal,
// so no CLI session keeps editing the worktree after its pod leaves the canvas.
func (s *Server) cancelClosedGoalPods(id string, arch *domain.ArchivedGoal) {
	if arch == nil {
		return
	}
	for _, pod := range orchestrator.ActivePods(arch.Tasks) {
		s.scheduler.CancelPod(id, pod, "Goal closed")
	}
}

func (s *Server) handleResolveInbox(w http.ResponseWriter, r *http.Request) {
	id, itemID := r.PathValue("id"), r.PathValue("itemId")
	var body struct {
		Action      string `json:"action"`
		Resolution  string `json:"resolution"`
		PinToMemory bool   `json:"pin_to_memory"`
		PinCamel    bool   `json:"pinToMemory"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid body"})
		return
	}
	pin := body.PinToMemory || body.PinCamel
	var resolvedItem *domain.InboxItem
	var planApproveResult *orchestrator.Result
	var closeApproved bool
	var closedGoal *domain.ArchivedGoal
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		for i := range b.InboxItems {
			if b.InboxItems[i].ID == itemID {
				b.InboxItems[i].Status = "resolved"
				b.InboxItems[i].Resolution = body.Resolution
				itemCopy := b.InboxItems[i]
				resolvedItem = &itemCopy
				break
			}
		}
		if resolvedItem == nil {
			return store.ErrNotFound
		}
		if resolvedItem.Kind == "plan_approval" {
			if !gateApproved(body.Action, body.Resolution) {
				if next, rErr := orchestrator.RejectGoalPlan(*b, resolvedItem.NodeID, gateNote(*resolvedItem, body.Resolution), false); rErr == nil {
					*b = next
				}
				return nil
			}
			res, aErr := orchestrator.ApproveGoalPlan(*b, resolvedItem.NodeID, nil, snap.TeamsForWorkspace(id), snap.PersonasForWorkspace(id), snap.SkillsForWorkspace(id), snap.Devices, s.cfg.SimMode)
			if errors.Is(aErr, orchestrator.ErrWorkstreamBusy) {
				for i := range b.InboxItems {
					if b.InboxItems[i].ID == itemID {
						b.InboxItems[i].Status = "open"
						b.InboxItems[i].Resolution = ""
					}
				}
				b.ChatMessages = append(b.ChatMessages, domain.ChatMessage{
					ID: uid("chat"), Sender: "orchestrator", Category: "goal", GoalID: resolvedItem.NodeID,
					IntentTag: "Plan", Timestamp: "Just now", Text: "Plan not started: " + aErr.Error() + ".",
				})
			} else if aErr == nil {
				*b = res.Board
				planApproveResult = &res
			}
			return nil
		}
		if resolvedItem.Kind == "close_review" {
			if !gateApproved(body.Action, body.Resolution) {
				if next, rErr := orchestrator.RequestCloseChanges(*b, resolvedItem.NodeID, gateNote(*resolvedItem, body.Resolution)); rErr == nil {
					*b = next
				}
			} else {
				teamName := "Active Team"
				for _, t := range snap.TeamsForWorkspace(id) {
					if t.ID == b.ActiveTeamID {
						teamName = t.Name
						break
					}
				}
				if next, arch, aErr := orchestrator.ApproveCloseReview(*b, resolvedItem.NodeID, teamName); aErr == nil {
					*b = next
					closeApproved = true
					closedGoal = arch
				}
			}
			return nil
		}
		for i := range b.Nodes {
			n := &b.Nodes[i]
			if n.ID == resolvedItem.NodeID && n.Type == "agent" {
				n.PendingGateID = ""
				if body.Action == "deny" {
					n.Status = "paused"
					n.WaitingOn = "Paused · Gate denied by Operator"
					n.Logs = append(n.Logs, "Gate denied: "+body.Resolution)
				} else {
					n.Status = "running"
					n.WaitingOn = ""
					n.ErrorMessage = ""
					for si := range n.Steps {
						if !n.Steps[si].Done {
							n.Steps[si].Done = true
							break
						}
					}
					n.Logs = append(n.Logs, "Operator decided: "+body.Resolution, "Continuing execution...")
				}
			} else if n.ID == resolvedItem.NodeID && n.Type == "diff" {
				if body.Action == "deny" {
					n.ReviewStatus = "changes_requested"
				} else {
					n.ReviewStatus = "approved"
				}
			} else if pin && n.Type == "memory" {
				n.Entries = append([]domain.MemoryEntry{{
					ID: uid("mem"), Category: "Decision",
					Text: resolvedItem.Title + ": " + body.Resolution, Source: "Operator Decision", UpdatedAt: "Just now",
				}}, n.Entries...)
			}
		}
		actVerb := "approved " + resolvedItem.AgentName
		if body.Action == "deny" {
			actVerb = "blocked " + resolvedItem.AgentName
		} else if body.Action == "answer" {
			actVerb = "answered " + resolvedItem.AgentName
		}
		kind := "gate"
		if pin {
			kind = "memory"
		}
		b.Activities = append([]domain.ActivityItem{{
			ID: uid("act"), Actor: "Operator", Action: actVerb, Detail: body.Resolution,
			NodeID: resolvedItem.NodeID, Timestamp: "Just now", Kind: kind,
		}}, b.Activities...)
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "inbox item not found"})
		return
	}
	if planApproveResult != nil {
		updated = s.applyOrchestratorSideEffects(id, updated, *planApproveResult)
	}
	if closeApproved {
		s.cancelClosedGoalPods(id, closedGoal)
		s.hub.Broadcast(id, protocol.EventGoalArchived, updated)
		writeJSON(w, http.StatusOK, updated)
		return
	}
	question := strings.TrimSpace(resolvedItem.Detail)
	if question == "" {
		question = resolvedItem.Title
	}
	s.scheduler.RelayGateResolution(id, resolvedItem.NodeID, resolvedItem.ID, body.Action, body.Resolution, question, pin)
	s.scheduler.EvaluateUnblocked(id)
	s.hub.Broadcast(id, protocol.EventGateResolved, updated)
	writeJSON(w, http.StatusOK, updated)
}

func matchDiffNode(n domain.CanvasNode, diffID string) bool {
	return n.Type == "diff" && (n.ID == diffID || (n.ShortID != "" && strings.EqualFold(n.ShortID, diffID)))
}

func (s *Server) handleApproveDiff(w http.ResponseWriter, r *http.Request) {
	id, diffID := r.PathValue("id"), r.PathValue("diffId")
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		realDiffID := ""
		filePath := ""
		for i := range b.Nodes {
			if matchDiffNode(b.Nodes[i], diffID) {
				b.Nodes[i].ReviewStatus = "approved"
				realDiffID = b.Nodes[i].ID
				filePath = b.Nodes[i].FilePath
				break
			}
		}
		if realDiffID == "" {
			return store.ErrNotFound
		}
		for i := range b.InboxItems {
			if b.InboxItems[i].NodeID == realDiffID && b.InboxItems[i].Status == "open" {
				b.InboxItems[i].Status = "resolved"
				b.InboxItems[i].Resolution = "Approved on workspace"
			}
		}
		b.Activities = append([]domain.ActivityItem{{
			ID: uid("act"), Actor: "Operator", Action: "approved " + filePath,
			Detail: "Unblocked downstream Orchestrator gates.", NodeID: realDiffID, Timestamp: "Just now", Kind: "diff",
		}}, b.Activities...)
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "diff not found"})
		return
	}
	s.scheduler.EvaluateUnblocked(id)
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRequestDiffChanges(w http.ResponseWriter, r *http.Request) {
	id, diffID := r.PathValue("id"), r.PathValue("diffId")
	var body struct {
		Note string `json:"note"`
	}
	_ = decodeJSON(r, &body)
	note := strings.TrimSpace(body.Note)
	if note == "" {
		note = "Address inline comments and tighten final draft."
	}
	var steeredPod *domain.CanvasNode
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		var realDiffID, sourceAgentID, filePath, author string
		for i := range b.Nodes {
			if matchDiffNode(b.Nodes[i], diffID) {
				b.Nodes[i].ReviewStatus = "changes_requested"
				realDiffID = b.Nodes[i].ID
				sourceAgentID = b.Nodes[i].SourceAgentID
				filePath = b.Nodes[i].FilePath
				author = b.Nodes[i].AuthorAgent
				b.Nodes[i].Comments = append(b.Nodes[i].Comments, domain.DiffComment{
					ID: uid("cmt"), Author: "Operator", Text: note, CreatedAt: "Just now", Resolved: false,
				})
				break
			}
		}
		if realDiffID == "" {
			return store.ErrNotFound
		}
		for i := range b.Nodes {
			if sourceAgentID != "" && b.Nodes[i].ID == sourceAgentID && b.Nodes[i].Type == "agent" {
				b.Nodes[i].Status = "revising"
				b.Nodes[i].Steps = append(b.Nodes[i].Steps, domain.AgentStep{ID: uid("st"), Label: "Revise " + path.Base(filePath) + " per review", Done: false})
				b.Nodes[i].Logs = append(b.Nodes[i].Logs, "Revision requested: "+note)
				p := b.Nodes[i]
				steeredPod = &p
			}
		}
		b.Activities = append([]domain.ActivityItem{{
			ID: uid("act"), Actor: "Operator", Action: "requested changes on " + filePath,
			Detail: "Orchestrator routed revision back to " + author, NodeID: realDiffID, Timestamp: "Just now", Kind: "diff",
		}}, b.Activities...)
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "diff not found"})
		return
	}
	if steeredPod != nil {
		s.scheduler.SteerPod(id, *steeredPod, note)
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAddDiffComment(w http.ResponseWriter, r *http.Request) {
	id, diffID := r.PathValue("id"), r.PathValue("diffId")
	var body struct {
		Text       string `json:"text"`
		LineNumber *int   `json:"line_number"`
		LineCamel  *int   `json:"lineNumber"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "comment text required"})
		return
	}
	ln := body.LineNumber
	if ln == nil {
		ln = body.LineCamel
	}
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		for i := range b.Nodes {
			if matchDiffNode(b.Nodes[i], diffID) {
				b.Nodes[i].Comments = append(b.Nodes[i].Comments, domain.DiffComment{
					ID: uid("cmt"), LineNumber: ln, Author: "Operator", Text: strings.TrimSpace(body.Text), CreatedAt: "Just now",
				})
				b.UpdatedAt = "Just now"
				return nil
			}
		}
		return store.ErrNotFound
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "diff not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleToggleDiffComment(w http.ResponseWriter, r *http.Request) {
	id, diffID, cmtID := r.PathValue("id"), r.PathValue("diffId"), r.PathValue("commentId")
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		for i := range b.Nodes {
			if matchDiffNode(b.Nodes[i], diffID) {
				for j := range b.Nodes[i].Comments {
					if b.Nodes[i].Comments[j].ID == cmtID {
						b.Nodes[i].Comments[j].Resolved = !b.Nodes[i].Comments[j].Resolved
						b.UpdatedAt = "Just now"
						return nil
					}
				}
				return store.ErrNotFound
			}
		}
		return store.ErrNotFound
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "diff or comment not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDownloadDiff(w http.ResponseWriter, r *http.Request) {
	id, diffID := r.PathValue("id"), r.PathValue("diffId")
	n, ok := s.store.GetOutputForWorkspace(id, diffID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	mode := r.URL.Query().Get("mode")
	content := artifacts.RenderClean(n.Lines)
	filename := path.Base(n.FilePath)
	if mode == "redline" {
		content = artifacts.RenderRedline(n.FilePath, n.Lines)
		filename += ".diff"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	_, _ = w.Write([]byte(content))
}

// --- Studio: Teams, Library, Devices ---

type apiError struct {
	status int
	msg    string
}

func (e *apiError) Error() string { return e.msg }

func teamExists(snap *domain.WorkspaceSnapshot, teamID string) bool {
	for _, t := range snap.Teams {
		if t.ID == teamID {
			return true
		}
	}
	return false
}

func (s *Server) handleListTeams(w http.ResponseWriter, r *http.Request) {
	if pathWS := r.PathValue("id"); pathWS != "" {
		teams, err := s.store.TeamsForWorkspace(pathWS)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, teams)
		return
	}
	wsID := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	if wsID != "" {
		teams, err := s.store.TeamsForWorkspace(wsID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, teams)
		return
	}
	snap := s.store.Snapshot()
	defWS := snap.DefaultWorkspaceID()
	writeJSON(w, http.StatusOK, snap.TeamsForWorkspace(defWS))
}

func (s *Server) handleGetTeam(w http.ResponseWriter, r *http.Request) {
	wsID, teamID := r.PathValue("id"), r.PathValue("teamId")
	team, ok := s.store.GetTeamForWorkspace(wsID, teamID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "team not found"})
		return
	}
	writeJSON(w, http.StatusOK, team)
}

func (s *Server) handleSaveTeam(w http.ResponseWriter, r *http.Request) {
	pathWS := r.PathValue("id")
	pathTeamID := r.PathValue("teamId")
	// Legacy unscoped routes may name the workspace with ?workspaceId=.
	wsID := pathWS
	if wsID == "" {
		wsID = strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	}

	var team domain.AgentTeam
	if err := decodeJSON(r, &team); err != nil || strings.TrimSpace(team.Name) == "" {
		if pathWS != "" {
			snap := s.store.Snapshot()
			if !snap.HasBoard(pathWS) {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
				return
			}
			if pathTeamID != "" && !snap.TeamAllowedIn(pathTeamID, pathWS) && teamExists(&snap, pathTeamID) {
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "team not found"})
				return
			}
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid team"})
		return
	}
	if pathTeamID != "" {
		team.ID = pathTeamID
	}
	if team.ID == "" {
		team.ID = uid("team")
	}
	if team.Members == nil {
		team.Members = []domain.TeamMember{}
	}
	if team.Guardrails == nil {
		team.Guardrails = []string{}
	}
	for i := range team.Members {
		m := &team.Members[i]
		if m.ID == "" {
			m.ID = uid("mem")
		}
		if m.SkillIDs == nil {
			m.SkillIDs = []string{}
		}
		seed := strings.TrimSpace(m.Name)
		if seed == "" {
			seed = m.ID
		}
		if m.AvatarURL == "" || strings.HasPrefix(m.AvatarURL, "data:image/svg+xml") {
			m.AvatarURL = avatar.RingsDataURI(seed)
		}
	}

	var saved domain.AgentTeam
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		var uerr error
		saved, uerr = snap.UpsertTeam(wsID, team)
		return uerr
	})
	if err != nil {
		var uw *domain.UnknownWorkspaceError
		switch {
		case errors.Is(err, domain.ErrWorkspaceNotFound), errors.Is(err, domain.ErrTeamNotFound):
			status := http.StatusNotFound
			if pathWS == "" && errors.Is(err, domain.ErrWorkspaceNotFound) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]any{"error": err.Error()})
		case errors.As(err, &uw):
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": uw.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		}
		return
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteTeam(w http.ResponseWriter, r *http.Request) {
	pathWS := r.PathValue("id")
	tid := r.PathValue("teamId")
	wsID := pathWS
	if wsID == "" {
		wsID = strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	}

	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		return snap.DeleteTeam(wsID, tid)
	})
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, domain.ErrTeamNotFound), errors.Is(err, domain.ErrWorkspaceNotFound):
			status = http.StatusNotFound
			if pathWS == "" && errors.Is(err, domain.ErrWorkspaceNotFound) {
				status = http.StatusBadRequest
			}
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": tid})
}

func (s *Server) handleSetActiveTeam(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		TeamID string `json:"teamId"`
	}
	if err := decodeJSON(r, &body); err != nil || body.TeamID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "teamId required"})
		return
	}
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, snap *domain.WorkspaceSnapshot) error {
		var team *domain.AgentTeam
		wsTeams := snap.TeamsForWorkspace(id)
		for i := range wsTeams {
			if wsTeams[i].ID == body.TeamID {
				team = &wsTeams[i]
				break
			}
		}
		if team == nil {
			return store.ErrNotFound
		}
		b.ActiveTeamID = team.ID
		for i := range b.Nodes {
			if b.Nodes[i].Type != "memory" {
				continue
			}
			existing := make(map[string]bool)
			for _, e := range b.Nodes[i].Entries {
				existing[e.Text] = true
			}
			for _, g := range team.Guardrails {
				if !existing[g] {
					b.Nodes[i].Entries = append([]domain.MemoryEntry{{
						ID: uid("mem"), Category: "Constraint", Text: g, Source: team.Name, UpdatedAt: "Just now",
					}}, b.Nodes[i].Entries...)
				}
			}
		}
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or team not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListPersonas(w http.ResponseWriter, r *http.Request) {
	if wsID := r.PathValue("id"); wsID != "" {
		list, err := s.store.PersonasForWorkspace(wsID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	if wsID := strings.TrimSpace(r.URL.Query().Get("workspaceId")); wsID != "" {
		list, err := s.store.PersonasForWorkspace(wsID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	// Legacy global route returns only global presets (never leaks workspace-private personas).
	writeJSON(w, http.StatusOK, s.store.Snapshot().PersonasForWorkspace(""))
}

func (s *Server) handleGetPersona(w http.ResponseWriter, r *http.Request) {
	wsID, pid := r.PathValue("id"), r.PathValue("personaId")
	p, ok := s.store.GetPersonaForWorkspace(wsID, pid)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "persona not found"})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleSavePersona(w http.ResponseWriter, r *http.Request) {
	pathWS := r.PathValue("id")
	pathPID := r.PathValue("personaId")
	var p domain.PersonaProfile
	if err := decodeJSON(r, &p); err != nil || strings.TrimSpace(p.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid persona"})
		return
	}
	if pathPID != "" {
		p.ID = pathPID
	}
	if pathWS != "" {
		saved, err := s.store.SavePersonaForWorkspace(pathWS, p)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or persona not found"})
			return
		}
		s.broadcastScopedSnapshot(pathWS)
		writeJSON(w, http.StatusOK, saved)
		return
	}
	if queryWS := strings.TrimSpace(r.URL.Query().Get("workspaceId")); queryWS != "" {
		saved, err := s.store.SavePersonaForWorkspace(queryWS, p)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or persona not found"})
			return
		}
		s.broadcastScopedSnapshot(queryWS)
		writeJSON(w, http.StatusOK, saved)
		return
	}
	if p.ID == "" {
		p.ID = uid("persona")
	}
	p.WorkspaceID = ""
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		for i := range snap.Personas {
			if snap.Personas[i].ID == p.ID {
				if snap.Personas[i].WorkspaceID != "" {
					return &apiError{status: http.StatusNotFound, msg: "persona not found"}
				}
				snap.Personas[i] = p
				return nil
			}
		}
		snap.Personas = append([]domain.PersonaProfile{p}, snap.Personas...)
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			writeJSON(w, ae.status, map[string]any{"error": ae.msg})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePersona(w http.ResponseWriter, r *http.Request) {
	pathWS := r.PathValue("id")
	pid := r.PathValue("personaId")
	if pathWS != "" {
		if err := s.store.DeletePersonaForWorkspace(pathWS, pid); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "persona not found"})
			return
		}
		s.broadcastScopedSnapshot(pathWS)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": pid})
		return
	}
	if queryWS := strings.TrimSpace(r.URL.Query().Get("workspaceId")); queryWS != "" {
		if err := s.store.DeletePersonaForWorkspace(queryWS, pid); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "persona not found"})
			return
		}
		s.broadcastScopedSnapshot(queryWS)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": pid})
		return
	}
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		next := make([]domain.PersonaProfile, 0, len(snap.Personas))
		for _, p := range snap.Personas {
			if p.ID == pid {
				if p.WorkspaceID != "" {
					return &apiError{status: http.StatusNotFound, msg: "persona not found"}
				}
				continue
			}
			next = append(next, p)
		}
		snap.Personas = next
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			writeJSON(w, ae.status, map[string]any{"error": ae.msg})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": pid})
}

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	if wsID := r.PathValue("id"); wsID != "" {
		list, err := s.store.SkillsForWorkspace(wsID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	if wsID := strings.TrimSpace(r.URL.Query().Get("workspaceId")); wsID != "" {
		list, err := s.store.SkillsForWorkspace(wsID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "workspace not found"})
			return
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot().SkillsForWorkspace(""))
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("skillId")
	sk, ok := s.store.GetSkillForWorkspace(wsID, sid)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "skill not found"})
		return
	}
	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleSaveSkill(w http.ResponseWriter, r *http.Request) {
	pathWS := r.PathValue("id")
	pathSID := r.PathValue("skillId")
	var sk domain.Skill
	if err := decodeJSON(r, &sk); err != nil || strings.TrimSpace(sk.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid skill"})
		return
	}
	if pathSID != "" {
		sk.ID = pathSID
	}
	if pathWS != "" {
		saved, err := s.store.SaveSkillForWorkspace(pathWS, sk)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or skill not found"})
			return
		}
		s.broadcastScopedSnapshot(pathWS)
		writeJSON(w, http.StatusOK, saved)
		return
	}
	if queryWS := strings.TrimSpace(r.URL.Query().Get("workspaceId")); queryWS != "" {
		saved, err := s.store.SaveSkillForWorkspace(queryWS, sk)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace or skill not found"})
			return
		}
		s.broadcastScopedSnapshot(queryWS)
		writeJSON(w, http.StatusOK, saved)
		return
	}
	if sk.ID == "" {
		sk.ID = uid("skill")
	}
	sk.WorkspaceID = ""
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		for i := range snap.Skills {
			if snap.Skills[i].ID == sk.ID {
				if snap.Skills[i].WorkspaceID != "" {
					return &apiError{status: http.StatusNotFound, msg: "skill not found"}
				}
				snap.Skills[i] = sk
				return nil
			}
		}
		snap.Skills = append([]domain.Skill{sk}, snap.Skills...)
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			writeJSON(w, ae.status, map[string]any{"error": ae.msg})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	pathWS := r.PathValue("id")
	sid := r.PathValue("skillId")
	if pathWS != "" {
		if err := s.store.DeleteSkillForWorkspace(pathWS, sid); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "skill not found"})
			return
		}
		s.broadcastScopedSnapshot(pathWS)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": sid})
		return
	}
	if queryWS := strings.TrimSpace(r.URL.Query().Get("workspaceId")); queryWS != "" {
		if err := s.store.DeleteSkillForWorkspace(queryWS, sid); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "skill not found"})
			return
		}
		s.broadcastScopedSnapshot(queryWS)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": sid})
		return
	}
	err := s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		next := make([]domain.Skill, 0, len(snap.Skills))
		for _, sk := range snap.Skills {
			if sk.ID == sid {
				if sk.WorkspaceID != "" {
					return &apiError{status: http.StatusNotFound, msg: "skill not found"}
				}
				continue
			}
			next = append(next, sk)
		}
		snap.Skills = next
		return nil
	})
	if err != nil {
		var ae *apiError
		if errors.As(err, &ae) {
			writeJSON(w, ae.status, map[string]any{"error": ae.msg})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	s.broadcastAllScoped(protocol.EventSnapshot)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": sid})
}

func (s *Server) handleCreatePairToken(w http.ResponseWriter, r *http.Request) {
	userID := "dev-operator"
	if u, ok := r.Context().Value(ctxUserKey).(domain.User); ok {
		userID = u.ID
	}
	pt, err := s.store.CreatePairingToken(userID, 15*time.Minute)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to generate pairing token"})
		return
	}
	hubURL := strings.TrimRight(s.store.GetSettings().PublicURL, "/")
	if hubURL == "" {
		hubURL = strings.TrimRight(s.cfg.PublicURL, "/")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code":      pt.Code,
		"expiresAt": pt.ExpiresAt,
		"command":   fmt.Sprintf("teefd pair --hub %s --token %s", hubURL, pt.Code),
	})
}

func (s *Server) handlePairDeviceExchange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token         string                   `json:"token"`
		Name          string                   `json:"name"`
		Hostname      string                   `json:"hostname"`
		OS            string                   `json:"os"`
		Location      string                   `json:"location"`
		InstalledClis []string                 `json:"installedClis"`
		Directories   []domain.DeviceDirectory `json:"directories"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "pairing token required"})
		return
	}
	if body.Name == "" {
		body.Name = body.Hostname
	}
	if body.OS == "" {
		body.OS = "macOS"
	}
	dev, rawDeviceToken, err := s.store.ExchangePairingToken(body.Token, domain.ClientDevice{
		Name:          body.Name,
		Hostname:      body.Hostname,
		OS:            body.OS,
		Location:      body.Location,
		InstalledClis: body.InstalledClis,
		Directories:   body.Directories,
	})
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "pairing token invalid or expired"})
		return
	}
	s.broadcastAllScoped(protocol.EventDeviceStatus)
	writeJSON(w, http.StatusOK, map[string]any{
		"device":      dev,
		"deviceToken": rawDeviceToken,
	})
}

func (s *Server) handleListDevices(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Snapshot().Devices)
}

func (s *Server) handleListDeviceFiles(w http.ResponseWriter, r *http.Request) {
	did := r.PathValue("id")
	snap := s.store.Snapshot()
	var dev *domain.ClientDevice
	for i := range snap.Devices {
		if snap.Devices[i].ID == did {
			d := snap.Devices[i]
			dev = &d
			break
		}
	}
	if dev == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "device not found"})
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 30
	if rawLim := strings.TrimSpace(r.URL.Query().Get("limit")); rawLim != "" {
		if n, err := strconv.Atoi(rawLim); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 80 {
		limit = 80
	}

	if s.hub.IsDeviceConnected(dev.ID) {
		reqFrame, err := protocol.NewDeviceFrame(
			protocol.FrameListFilesReq, dev.ID, "", "", "",
			protocol.ListFilesReqPayload{Query: q, Limit: limit},
		)
		if err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			resp, rErr := s.hub.RequestDevice(ctx, dev.ID, reqFrame)
			cancel()
			if rErr == nil {
				var payload protocol.ListFilesResPayload
				if uErr := json.Unmarshal(resp.Payload, &payload); uErr == nil {
					if payload.Entries == nil {
						payload.Entries = []protocol.FileEntry{}
					}
					writeJSON(w, http.StatusOK, map[string]any{
						"deviceId":   dev.ID,
						"deviceName": dev.Name,
						"online":     true,
						"entries":    payload.Entries,
						"error":      payload.Error,
					})
					return
				}
			}
		}
	}

	// Fallback when device is offline or simulated: return shared root directories matching query.
	qLower := strings.ToLower(q)
	entries := make([]protocol.FileEntry, 0, len(dev.Directories))
	for _, dir := range dev.Directories {
		if qLower != "" &&
			!strings.Contains(strings.ToLower(dir.Path), qLower) &&
			!strings.Contains(strings.ToLower(dir.RepoName), qLower) {
			continue
		}
		name := dir.RepoName
		if name == "" {
			name = path.Base(dir.Path)
		}
		entries = append(entries, protocol.FileEntry{
			Path:    dir.Path,
			RelPath: name,
			Name:    name,
			IsDir:   true,
			Root:    dir.Path,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deviceId":   dev.ID,
		"deviceName": dev.Name,
		"online":     dev.Status != "offline" && s.hub.IsDeviceConnected(dev.ID),
		"fallback":   true,
		"entries":    entries,
	})
}

func (s *Server) handleCreateManualDevice(w http.ResponseWriter, r *http.Request) {
	var dev domain.ClientDevice
	if err := decodeJSON(r, &dev); err != nil || strings.TrimSpace(dev.Name) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid device"})
		return
	}
	dev.ID = uid("dev")
	dev.Status = "online"
	dev.LastSeen = "Connected now"
	for i := range dev.Directories {
		if dev.Directories[i].ID == "" {
			dev.Directories[i].ID = uid("dir")
		}
	}
	_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		snap.Devices = append([]domain.ClientDevice{dev}, snap.Devices...)
		return nil
	})
	s.broadcastAllScoped(protocol.EventDeviceStatus)
	writeJSON(w, http.StatusCreated, dev)
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	did := r.PathValue("id")
	s.hub.DisconnectDevice(did)
	_ = s.store.RemoveDevice(did)
	s.broadcastAllScoped(protocol.EventDeviceStatus)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": did})
}

func (s *Server) handleToggleDeviceStatus(w http.ResponseWriter, r *http.Request) {
	did := r.PathValue("id")
	_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		for i := range snap.Devices {
			if snap.Devices[i].ID == did {
				if snap.Devices[i].Status == "offline" {
					snap.Devices[i].Status = "online"
					snap.Devices[i].LastSeen = "Connected now"
				} else {
					snap.Devices[i].Status = "offline"
					snap.Devices[i].LastSeen = "Disconnected"
				}
			}
		}
		return nil
	})
	s.broadcastAllScoped(protocol.EventDeviceStatus)
	writeJSON(w, http.StatusOK, s.store.Snapshot().Devices)
}

func (s *Server) handleAddDeviceDirectory(w http.ResponseWriter, r *http.Request) {
	did := r.PathValue("id")
	var dir domain.DeviceDirectory
	if err := decodeJSON(r, &dir); err != nil || strings.TrimSpace(dir.Path) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "directory path required"})
		return
	}
	dir.ID = uid("dir")
	if dir.RepoName == "" {
		dir.RepoName = path.Base(dir.Path)
	}
	_ = s.store.Mutate(func(snap *domain.WorkspaceSnapshot) error {
		for i := range snap.Devices {
			if snap.Devices[i].ID == did {
				snap.Devices[i].Directories = append(snap.Devices[i].Directories, dir)
			}
		}
		return nil
	})
	s.broadcastAllScoped(protocol.EventDeviceStatus)
	writeJSON(w, http.StatusCreated, dir)
}

func (s *Server) handleToggleMount(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		DeviceID    string `json:"deviceId"`
		DirectoryID string `json:"directoryId"`
	}
	if err := decodeJSON(r, &body); err != nil || body.DeviceID == "" || body.DirectoryID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "deviceId and directoryId required"})
		return
	}
	updated, err := s.store.MutateBoard(id, func(b *domain.Board, _ *domain.WorkspaceSnapshot) error {
		exists := false
		next := make([]domain.MountedDirectory, 0, len(b.MountedDirectories))
		for _, m := range b.MountedDirectories {
			if m.DeviceID == body.DeviceID && m.DirectoryID == body.DirectoryID {
				exists = true
				continue
			}
			next = append(next, m)
		}
		if !exists {
			next = append(next, domain.MountedDirectory{DeviceID: body.DeviceID, DirectoryID: body.DirectoryID})
		}
		b.MountedDirectories = next
		b.UpdatedAt = "Just now"
		return nil
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	s.hub.Broadcast(id, protocol.EventNodeUpsert, updated)
	writeJSON(w, http.StatusOK, updated)
}

// --- WebSockets ---

func (s *Server) handleBrowserWS(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	snap, err := s.store.SnapshotForWorkspace(wsID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "workspace not found"})
		return
	}
	s.hub.ServeBrowserWS(w, r, wsID, snap)
}

func (s *Server) handleDeviceWS(w http.ResponseWriter, r *http.Request) {
	rawToken := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if rawToken == "" {
		rawToken = r.URL.Query().Get("token")
	}
	dev, err := s.store.AuthenticateDevice(rawToken)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid device token"})
		return
	}
	s.hub.ServeDeviceWS(w, r, dev.ID)
}

// --- Embedded / Static Frontend SPA ---

func (s *Server) spaHandler() http.Handler {
	var fsys fs.FS
	if s.cfg.WebDir != "" {
		fsys = os.DirFS(s.cfg.WebDir)
	} else {
		fsys = s.cfg.WebFS
	}
	if fsys == nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(fsys))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws/") {
			http.NotFound(w, r)
			return
		}
		cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if cleanPath == "" || cleanPath == "." {
			cleanPath = "index.html"
		}
		if f, err := fsys.Open(cleanPath); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// Fallback to index.html for SPA routes
		raw, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(raw)
	})
}
