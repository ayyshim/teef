package store

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ayyshim/teef/backend/internal/auth"
	"github.com/ayyshim/teef/backend/internal/avatar"
	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExpired  = errors.New("token expired or already used")

	// ErrDomainNotAllowed means the email has no account and its domain is not in the allowed list.
	ErrDomainNotAllowed = errors.New("this email domain is not allowed to sign up")
)

type persistedState struct {
	Users         map[string]domain.User               `json:"users"`
	MagicLinks    map[string]domain.MagicLink          `json:"magicLinks"`
	Sessions      map[string]domain.UserSession        `json:"sessions"`
	PairingTokens map[string]domain.DevicePairingToken `json:"pairingTokens"`
	DeviceTokens  map[string]string                    `json:"deviceTokens"` // tokenHash -> deviceID
	Settings      domain.HubSettings                   `json:"settings"`
	Snapshot      domain.WorkspaceSnapshot             `json:"snapshot"`
	// PresetVersion is the preset set the snapshot has been backfilled to (see backfillPresets).
	PresetVersion int `json:"presetVersion,omitempty"`
}

// Persistence handles durable saving/loading of Hub state (file or PostgreSQL).
type Persistence interface {
	Load(ctx context.Context) (*persistedState, error)
	Save(ctx context.Context, st *persistedState) error
	Close()
}

type Store struct {
	mu            sync.RWMutex
	users         map[string]domain.User // id -> user
	magicLinks    map[string]domain.MagicLink
	sessions      map[string]domain.UserSession
	pairingTokens map[string]domain.DevicePairingToken
	deviceTokens  map[string]string // tokenHash -> deviceID
	settings      domain.HubSettings
	snapshot      domain.WorkspaceSnapshot
	presetVersion int
	persist       Persistence
}

func defaultHubSettings() domain.HubSettings {
	smtpCfg := auth.LoadMailerConfigFromEnv()
	email := domain.EmailConfig{
		Provider:  "none",
		FromEmail: smtpCfg.From,
		FromName:  "Teef",
		SMTPHost:  smtpCfg.Host,
		SMTPPort:  smtpCfg.Port,
		SMTPUser:  smtpCfg.User,
		SMTPPass:  smtpCfg.Pass,
	}
	if smtpCfg.Enabled() {
		email.Provider = "smtp"
	}
	pub := os.Getenv("TEEF_PUBLIC_URL")
	if pub == "" {
		pub = "http://localhost:8080"
	}
	return domain.HubSettings{
		Initialized:   false,
		InstanceTitle: "Teef",
		PublicURL:     pub,
		Email:         email,
		Discord: domain.DiscordConfig{
			Enabled:       false,
			NotifyGoals:   true,
			NotifyGates:   true,
			NotifySteer:   true,
			NotifyDisband: true,
			NotifyDevice:  true,
		},
	}
}

func New(ctx context.Context, persist Persistence, seedSim bool) (*Store, error) {
	s := &Store{
		users:         make(map[string]domain.User),
		magicLinks:    make(map[string]domain.MagicLink),
		sessions:      make(map[string]domain.UserSession),
		pairingTokens: make(map[string]domain.DevicePairingToken),
		deviceTokens:  make(map[string]string),
		settings:      defaultHubSettings(),
		persist:       persist,
	}

	if persist != nil {
		if loaded, err := persist.Load(ctx); err == nil && loaded != nil && len(loaded.Snapshot.Boards) > 0 {
			if loaded.Users != nil {
				s.users = loaded.Users
			}
			if loaded.MagicLinks != nil {
				s.magicLinks = loaded.MagicLinks
			}
			if loaded.Sessions != nil {
				s.sessions = loaded.Sessions
			}
			if loaded.PairingTokens != nil {
				s.pairingTokens = loaded.PairingTokens
			}
			if loaded.DeviceTokens != nil {
				s.deviceTokens = loaded.DeviceTokens
			}
			if loaded.Settings.InstanceTitle != "" || loaded.Settings.Initialized {
				s.settings = loaded.Settings
			}
			addedPresets := 0
			if loaded.PresetVersion < PresetVersion {
				addedPresets = backfillPresets(&loaded.Snapshot, loaded.PresetVersion)
			}
			s.presetVersion = max(loaded.PresetVersion, PresetVersion)
			backfilledShortIDs := loaded.Snapshot.BackfillShortIDs()
			loaded.Snapshot.Normalize()
			migratedTeams := migrateTeamsToAllowedWorkspaces(&loaded.Snapshot)
			backfilledShortIDs += loaded.Snapshot.BackfillShortIDs()
			migratedMedia := migrateImageNodesToMedia(&loaded.Snapshot)
			ensureTeamAvatars(loaded.Snapshot.Teams)
			for i := range loaded.Snapshot.Boards {
				loaded.Snapshot.Boards[i].OrchestratorThinking = false
			}
			if !seedSim {
				// Real devices start offline on Hub boot until their teefd daemon connects over WebSocket
				for i := range loaded.Snapshot.Devices {
					loaded.Snapshot.Devices[i].Status = "offline"
					loaded.Snapshot.Devices[i].LastSeen = "Offline"
				}
			}
			s.snapshot = loaded.Snapshot
			if migratedTeams > 0 || backfilledShortIDs > 0 || migratedMedia > 0 || loaded.PresetVersion < PresetVersion {
				if err := s.flushLocked(); err != nil {
					log.Printf("[store] warning: failed to save migrated workspace state: %v", err)
				}
				if migratedTeams > 0 {
					log.Printf("[store] migrated %d teams to allowed workspaces", migratedTeams)
				}
				if migratedMedia > 0 {
					log.Printf("[store] migrated %d media nodes", migratedMedia)
				}
				if backfilledShortIDs > 0 {
					log.Printf("[store] backfilled %d short IDs", backfilledShortIDs)
				}
				if addedPresets > 0 {
					log.Printf("[store] added %d preset personas/skills (preset version %d)", addedPresets, PresetVersion)
				}
			}
			return s, nil
		}
	}

	s.seedDefaults(seedSim)
	s.snapshot.Normalize()
	ensureTeamAvatars(s.snapshot.Teams)
	_ = s.flushLocked()
	return s, nil
}

func ensureTeamAvatars(teams []domain.AgentTeam) {
	for ti := range teams {
		for mi := range teams[ti].Members {
			m := &teams[ti].Members[mi]
			if m.AvatarURL == "" {
				seed := m.Name
				if seed == "" {
					seed = m.ID
				}
				m.AvatarURL = avatar.RingsDataURI(seed)
			}
		}
	}
}

func (s *Store) seedDefaults(simMode bool) {
	s.presetVersion = PresetVersion
	if simMode {
		s.snapshot = domain.WorkspaceSnapshot{
			Boards:   DefaultBoards(),
			Teams:    DefaultTeams(),
			Personas: DefaultPersonas(),
			Skills:   DefaultSkills(),
			Devices:  DefaultDevices(),
		}
		return
	}
	s.snapshot = domain.WorkspaceSnapshot{
		Boards:   []domain.Board{CreateBlankBoard("Main Workspace", "")},
		Teams:    []domain.AgentTeam{},
		Personas: DefaultPersonas(),
		Skills:   DefaultSkills(),
		Devices:  []domain.ClientDevice{},
	}
}

func (s *Store) ResetPresets(simMode bool) domain.WorkspaceSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDefaults(simMode)
	s.snapshot.Normalize()
	ensureTeamAvatars(s.snapshot.Teams)
	_ = s.flushLocked()
	return cloneSnapshot(s.snapshot)
}

func (s *Store) Close() {
	if s.persist != nil {
		s.persist.Close()
	}
}

func (s *Store) flushLocked() error {
	if s.persist == nil {
		return nil
	}
	st := &persistedState{
		Users:         s.users,
		MagicLinks:    s.magicLinks,
		Sessions:      s.sessions,
		PairingTokens: s.pairingTokens,
		DeviceTokens:  s.deviceTokens,
		Settings:      s.settings,
		Snapshot:      s.snapshot,
		PresetVersion: s.presetVersion,
	}
	return s.persist.Save(context.Background(), st)
}

// --- Hub Settings & Initial Setup ---

func (s *Store) GetSettings() domain.HubSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Store) UpdateSettings(fn func(cur *domain.HubSettings)) domain.HubSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.settings)
	_ = s.flushLocked()
	return s.settings
}

// CompleteInitialSetup persists initial Hub settings, creates the operator admin account, and opens a session.
func (s *Store) CompleteInitialSetup(settings domain.HubSettings, displayName string) (domain.HubSettings, domain.User, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.settings.Initialized {
		return domain.HubSettings{}, domain.User{}, "", errors.New("hub is already initialized")
	}

	now := time.Now().UTC()
	email := strings.ToLower(strings.TrimSpace(settings.AdminEmail))
	if displayName == "" {
		displayName = strings.Split(email, "@")[0]
	}
	if strings.TrimSpace(settings.InstanceTitle) == "" {
		settings.InstanceTitle = "Teef"
	}
	if strings.TrimSpace(settings.PublicURL) == "" {
		settings.PublicURL = s.settings.PublicURL
	}
	settings.AdminEmail = email
	settings.Initialized = true
	s.settings = settings

	var user domain.User
	found := false
	for _, u := range s.users {
		if strings.EqualFold(u.Email, email) {
			user = u
			found = true
			break
		}
	}
	if !found {
		user = domain.User{
			ID:          uuid.NewString(),
			Email:       email,
			DisplayName: displayName,
			CreatedAt:   now,
		}
		s.users[user.ID] = user
	}

	rawSess, err := auth.GenerateToken(32)
	if err != nil {
		return domain.HubSettings{}, domain.User{}, "", err
	}
	sess := domain.UserSession{
		TokenHash:    auth.HashToken(rawSess),
		UserID:       user.ID,
		TOTPVerified: true,
		ExpiresAt:    now.Add(7 * 24 * time.Hour),
		CreatedAt:    now,
	}
	s.sessions[sess.TokenHash] = sess
	_ = s.flushLocked()
	return s.settings, user, rawSess, nil
}

func cloneSnapshot(in domain.WorkspaceSnapshot) domain.WorkspaceSnapshot {
	b, _ := json.Marshal(in)
	var out domain.WorkspaceSnapshot
	_ = json.Unmarshal(b, &out)
	out.Normalize()
	return out
}

func cloneBoard(in domain.Board) domain.Board {
	b, _ := json.Marshal(in)
	var out domain.Board
	_ = json.Unmarshal(b, &out)
	out.Normalize()
	return out
}

// --- Auth: Magic Link, Sessions & TOTP ---

// userByEmailLocked finds a user by email (case-insensitive). Caller must hold s.mu.
func (s *Store) userByEmailLocked(email string) (domain.User, bool) {
	for _, u := range s.users {
		if strings.EqualFold(u.Email, email) {
			return u, true
		}
	}
	return domain.User{}, false
}

// CreateMagicLink issues a sign-in link. Emails without an account are rejected with
// ErrDomainNotAllowed when the allowed-domains list is set and does not include their domain.
func (s *Store) CreateMagicLink(email, displayName string, ttl time.Duration) (string, domain.MagicLink, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.userByEmailLocked(normEmail); !exists && !auth.EmailDomainAllowed(normEmail, s.settings.AllowedEmailDomains) {
		return "", domain.MagicLink{}, ErrDomainNotAllowed
	}

	rawToken, err := auth.GenerateToken(32)
	if err != nil {
		return "", domain.MagicLink{}, err
	}
	if displayName == "" {
		displayName = strings.Split(normEmail, "@")[0]
	}
	ml := domain.MagicLink{
		TokenHash:   auth.HashToken(rawToken),
		Email:       normEmail,
		DisplayName: displayName,
		ExpiresAt:   time.Now().UTC().Add(ttl),
		CreatedAt:   time.Now().UTC(),
	}
	s.magicLinks[ml.TokenHash] = ml
	_ = s.flushLocked()
	return rawToken, ml, nil
}

func (s *Store) ConsumeMagicLink(rawToken string) (domain.User, string, domain.UserSession, error) {
	hash := auth.HashToken(rawToken)
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	ml, ok := s.magicLinks[hash]
	if !ok || ml.ConsumedAt != nil || now.After(ml.ExpiresAt) {
		return domain.User{}, "", domain.UserSession{}, ErrExpired
	}
	ml.ConsumedAt = &now
	s.magicLinks[hash] = ml

	user, found := s.userByEmailLocked(ml.Email)
	if !found {
		// The list may have changed since the link was issued; links are single-use, so it stays consumed.
		if !auth.EmailDomainAllowed(ml.Email, s.settings.AllowedEmailDomains) {
			_ = s.flushLocked()
			return domain.User{}, "", domain.UserSession{}, ErrDomainNotAllowed
		}
		user = domain.User{
			ID:          uuid.NewString(),
			Email:       ml.Email,
			DisplayName: ml.DisplayName,
			CreatedAt:   now,
		}
		s.users[user.ID] = user
	}

	rawSess, err := auth.GenerateToken(32)
	if err != nil {
		return domain.User{}, "", domain.UserSession{}, err
	}
	sess := domain.UserSession{
		TokenHash:    auth.HashToken(rawSess),
		UserID:       user.ID,
		TOTPVerified: !user.TOTPEnabled,
		ExpiresAt:    now.Add(7 * 24 * time.Hour),
		CreatedAt:    now,
	}
	s.sessions[sess.TokenHash] = sess
	_ = s.flushLocked()
	return user, rawSess, sess, nil
}

func (s *Store) GetSession(rawToken string) (domain.User, domain.UserSession, error) {
	if rawToken == "" {
		return domain.User{}, domain.UserSession{}, ErrNotFound
	}
	hash := auth.HashToken(rawToken)
	s.mu.RLock()
	defer s.mu.RUnlock()

	sess, ok := s.sessions[hash]
	if !ok || time.Now().UTC().After(sess.ExpiresAt) {
		return domain.User{}, domain.UserSession{}, ErrExpired
	}
	user, ok := s.users[sess.UserID]
	if !ok {
		return domain.User{}, domain.UserSession{}, ErrNotFound
	}
	return user, sess, nil
}

func (s *Store) MarkSessionTOTPVerified(rawToken string) error {
	hash := auth.HashToken(rawToken)
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[hash]
	if !ok {
		return ErrNotFound
	}
	sess.TOTPVerified = true
	s.sessions[hash] = sess
	return s.flushLocked()
}

func (s *Store) DeleteSession(rawToken string) {
	if rawToken == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, auth.HashToken(rawToken))
	_ = s.flushLocked()
	s.mu.Unlock()
}

func (s *Store) SetPendingTOTPSecret(userID, secret string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	u.TOTPSecret = secret
	s.users[userID] = u
	_ = s.flushLocked()
	return u, nil
}

func (s *Store) EnableTOTP(userID string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	u.TOTPEnabled = true
	s.users[userID] = u
	_ = s.flushLocked()
	return u, nil
}

func (s *Store) DisableTOTP(userID string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	u.TOTPEnabled = false
	u.TOTPSecret = ""
	s.users[userID] = u
	_ = s.flushLocked()
	return u, nil
}

// --- Device Pairing & Token Auth ---

func (s *Store) CreatePairingToken(userID string, ttl time.Duration) (domain.DevicePairingToken, error) {
	code, err := auth.GeneratePairingCode()
	if err != nil {
		return domain.DevicePairingToken{}, err
	}
	pt := domain.DevicePairingToken{
		Code:      code,
		UserID:    userID,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}
	s.mu.Lock()
	s.pairingTokens[code] = pt
	_ = s.flushLocked()
	s.mu.Unlock()
	return pt, nil
}

func (s *Store) ExchangePairingToken(code string, dev domain.ClientDevice) (domain.ClientDevice, string, error) {
	norm := strings.ToUpper(strings.TrimSpace(code))
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	pt, ok := s.pairingTokens[norm]
	if !ok || pt.ConsumedAt != nil || now.After(pt.ExpiresAt) {
		return domain.ClientDevice{}, "", ErrExpired
	}
	pt.ConsumedAt = &now
	s.pairingTokens[norm] = pt

	rawDeviceToken, err := auth.GenerateToken(32)
	if err != nil {
		return domain.ClientDevice{}, "", err
	}
	if dev.ID == "" {
		dev.ID = "dev-" + uuid.NewString()[:8]
	}
	dev.UserID = pt.UserID
	dev.Status = "offline"
	dev.LastSeen = "Paired · waiting for daemon"
	dev.TokenHash = auth.HashToken(rawDeviceToken)

	s.deviceTokens[dev.TokenHash] = dev.ID
	s.upsertDeviceLocked(dev)
	_ = s.flushLocked()
	return dev, rawDeviceToken, nil
}

func (s *Store) AuthenticateDevice(rawToken string) (domain.ClientDevice, error) {
	if rawToken == "" {
		return domain.ClientDevice{}, ErrNotFound
	}
	hash := auth.HashToken(rawToken)
	s.mu.RLock()
	defer s.mu.RUnlock()
	devID, ok := s.deviceTokens[hash]
	if !ok {
		return domain.ClientDevice{}, ErrNotFound
	}
	for _, d := range s.snapshot.Devices {
		if d.ID == devID {
			return d, nil
		}
	}
	return domain.ClientDevice{}, ErrNotFound
}

func (s *Store) upsertDeviceLocked(dev domain.ClientDevice) {
	for i := range s.snapshot.Devices {
		if s.snapshot.Devices[i].ID == dev.ID {
			s.snapshot.Devices[i] = dev
			return
		}
	}
	s.snapshot.Devices = append([]domain.ClientDevice{dev}, s.snapshot.Devices...)
}

// --- Snapshot & Mutators ---

func (s *Store) Snapshot() domain.WorkspaceSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSnapshot(s.snapshot)
}

func (s *Store) SnapshotForWorkspace(workspaceID string) (domain.WorkspaceSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	foundIdx := -1
	for i, b := range s.snapshot.Boards {
		if b.ID == workspaceID {
			foundIdx = i
			break
		}
	}
	if foundIdx == -1 {
		return domain.WorkspaceSnapshot{}, ErrNotFound
	}
	cp := cloneSnapshot(s.snapshot)
	cp.Teams = cp.TeamsForWorkspace(workspaceID)
	cp.Personas = cp.PersonasForWorkspace(workspaceID)
	cp.Skills = cp.SkillsForWorkspace(workspaceID)

	ownedTeams := make(map[string]bool, len(cp.Teams))
	for _, t := range cp.Teams {
		ownedTeams[t.ID] = true
	}
	for i := range cp.Boards {
		if cp.Boards[i].ID == workspaceID {
			if cp.Boards[i].ActiveTeamID != "" && !ownedTeams[cp.Boards[i].ActiveTeamID] {
				cp.Boards[i].ActiveTeamID = ""
			}
			continue
		}
		cp.Boards[i] = domain.WorkspaceSummary(cp.Boards[i])
	}
	return cp, nil
}

// WorkspaceSummaries returns metadata-only stubs for all workspaces without leaking private board contents.
func (s *Store) WorkspaceSummaries() []domain.Board {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Board, len(s.snapshot.Boards))
	for i, b := range s.snapshot.Boards {
		out[i] = domain.WorkspaceSummary(b)
	}
	return out
}

func matchNodeID(n domain.CanvasNode, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	return strings.ToLower(n.ID) == q || (n.ShortID != "" && strings.ToLower(n.ShortID) == q)
}

func (s *Store) listNodesByTypeForWorkspace(workspaceID, nodeType string) ([]domain.CanvasNode, error) {
	board, ok := s.GetBoard(workspaceID)
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]domain.CanvasNode, 0)
	for _, n := range board.Nodes {
		if n.Type == nodeType {
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *Store) getNodeByTypeForWorkspace(workspaceID, nodeType, nodeID string) (domain.CanvasNode, bool) {
	board, ok := s.GetBoard(workspaceID)
	if !ok {
		return domain.CanvasNode{}, false
	}
	for _, n := range board.Nodes {
		if n.Type == nodeType && matchNodeID(n, nodeID) {
			return n, true
		}
	}
	return domain.CanvasNode{}, false
}

func (s *Store) ListGoalsForWorkspace(workspaceID string) ([]domain.CanvasNode, error) {
	return s.listNodesByTypeForWorkspace(workspaceID, "goal")
}

func (s *Store) GetGoalForWorkspace(workspaceID, goalID string) (domain.CanvasNode, bool) {
	return s.getNodeByTypeForWorkspace(workspaceID, "goal", goalID)
}

func (s *Store) ListPodsForWorkspace(workspaceID string) ([]domain.CanvasNode, error) {
	return s.listNodesByTypeForWorkspace(workspaceID, "agent")
}

func (s *Store) GetPodForWorkspace(workspaceID, podID string) (domain.CanvasNode, bool) {
	return s.getNodeByTypeForWorkspace(workspaceID, "agent", podID)
}

func (s *Store) ListOutputsForWorkspace(workspaceID string) ([]domain.CanvasNode, error) {
	return s.listNodesByTypeForWorkspace(workspaceID, "diff")
}

func (s *Store) GetOutputForWorkspace(workspaceID, outputID string) (domain.CanvasNode, bool) {
	return s.getNodeByTypeForWorkspace(workspaceID, "diff", outputID)
}

func (s *Store) ListMemoryForWorkspace(workspaceID string) ([]domain.CanvasNode, error) {
	return s.listNodesByTypeForWorkspace(workspaceID, "memory")
}

func (s *Store) GetMemoryForWorkspace(workspaceID, nodeID string) (domain.CanvasNode, bool) {
	return s.getNodeByTypeForWorkspace(workspaceID, "memory", nodeID)
}

func (s *Store) ListAttachmentsForWorkspace(workspaceID, goalID, podID string) ([]domain.Attachment, error) {
	board, ok := s.GetBoard(workspaceID)
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]domain.Attachment, 0, len(board.Attachments))
	for _, a := range board.Attachments {
		if a.WorkspaceID != "" && a.WorkspaceID != workspaceID {
			continue
		}
		if goalID != "" && a.GoalID != goalID {
			continue
		}
		if podID != "" && a.PodID != podID {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *Store) GetAttachmentForWorkspace(workspaceID, attID string) (domain.Attachment, bool) {
	board, ok := s.GetBoard(workspaceID)
	if !ok {
		return domain.Attachment{}, false
	}
	q := strings.ToLower(strings.TrimSpace(attID))
	for _, a := range board.Attachments {
		if a.WorkspaceID != "" && a.WorkspaceID != workspaceID {
			continue
		}
		if strings.ToLower(a.ID) == q || (a.ShortID != "" && strings.ToLower(a.ShortID) == q) {
			return a, true
		}
	}
	for _, ag := range board.ArchivedGoals {
		for _, a := range ag.Attachments {
			if a.WorkspaceID != "" && a.WorkspaceID != workspaceID {
				continue
			}
			if strings.ToLower(a.ID) == q || (a.ShortID != "" && strings.ToLower(a.ShortID) == q) {
				return a, true
			}
		}
	}
	return domain.Attachment{}, false
}

func (s *Store) PersonasForWorkspace(workspaceID string) ([]domain.PersonaProfile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasBoardLocked(workspaceID) {
		return nil, ErrNotFound
	}
	src := s.snapshot.PersonasForWorkspace(workspaceID)
	out := make([]domain.PersonaProfile, len(src))
	for i, p := range src {
		out[i] = domain.ClonePersona(p)
	}
	return out, nil
}

func (s *Store) GetPersonaForWorkspace(workspaceID, personaID string) (domain.PersonaProfile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasBoardLocked(workspaceID) {
		return domain.PersonaProfile{}, false
	}
	for _, p := range s.snapshot.Personas {
		if p.ID == personaID && (p.WorkspaceID == "" || p.WorkspaceID == workspaceID) {
			return domain.ClonePersona(p), true
		}
	}
	return domain.PersonaProfile{}, false
}

func (s *Store) SavePersonaForWorkspace(workspaceID string, p domain.PersonaProfile) (domain.PersonaProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasBoardLocked(workspaceID) {
		return domain.PersonaProfile{}, ErrNotFound
	}
	if p.ID == "" {
		p.ID = "persona-" + uuid.NewString()[:8]
	}
	p.WorkspaceID = workspaceID
	p.IsPreset = false
	p = domain.ClonePersona(p)
	for i := range s.snapshot.Personas {
		if s.snapshot.Personas[i].ID == p.ID {
			if s.snapshot.Personas[i].WorkspaceID != workspaceID {
				return domain.PersonaProfile{}, ErrNotFound
			}
			s.snapshot.Personas[i] = p
			s.snapshot.BackfillShortIDs()
			_ = s.flushLocked()
			return domain.ClonePersona(s.snapshot.Personas[i]), nil
		}
	}
	s.snapshot.Personas = append([]domain.PersonaProfile{p}, s.snapshot.Personas...)
	s.snapshot.BackfillShortIDs()
	_ = s.flushLocked()
	return domain.ClonePersona(s.snapshot.Personas[0]), nil
}

func (s *Store) DeletePersonaForWorkspace(workspaceID, personaID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasBoardLocked(workspaceID) {
		return ErrNotFound
	}
	found := false
	next := make([]domain.PersonaProfile, 0, len(s.snapshot.Personas))
	for _, p := range s.snapshot.Personas {
		if p.ID == personaID {
			if p.WorkspaceID != workspaceID {
				return ErrNotFound
			}
			found = true
			continue
		}
		next = append(next, p)
	}
	if !found {
		return ErrNotFound
	}
	s.snapshot.Personas = next
	return s.flushLocked()
}

func (s *Store) SkillsForWorkspace(workspaceID string) ([]domain.Skill, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasBoardLocked(workspaceID) {
		return nil, ErrNotFound
	}
	src := s.snapshot.SkillsForWorkspace(workspaceID)
	out := make([]domain.Skill, len(src))
	for i, sk := range src {
		out[i] = domain.CloneSkill(sk)
	}
	return out, nil
}

func (s *Store) GetSkillForWorkspace(workspaceID, skillID string) (domain.Skill, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.hasBoardLocked(workspaceID) {
		return domain.Skill{}, false
	}
	for _, sk := range s.snapshot.Skills {
		if sk.ID == skillID && (sk.WorkspaceID == "" || sk.WorkspaceID == workspaceID) {
			return domain.CloneSkill(sk), true
		}
	}
	return domain.Skill{}, false
}

func (s *Store) SaveSkillForWorkspace(workspaceID string, sk domain.Skill) (domain.Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasBoardLocked(workspaceID) {
		return domain.Skill{}, ErrNotFound
	}
	if sk.ID == "" {
		sk.ID = "skill-" + uuid.NewString()[:8]
	}
	sk.WorkspaceID = workspaceID
	sk.IsPreset = false
	sk = domain.CloneSkill(sk)
	for i := range s.snapshot.Skills {
		if s.snapshot.Skills[i].ID == sk.ID {
			if s.snapshot.Skills[i].WorkspaceID != workspaceID {
				return domain.Skill{}, ErrNotFound
			}
			s.snapshot.Skills[i] = sk
			s.snapshot.BackfillShortIDs()
			_ = s.flushLocked()
			return domain.CloneSkill(s.snapshot.Skills[i]), nil
		}
	}
	s.snapshot.Skills = append([]domain.Skill{sk}, s.snapshot.Skills...)
	s.snapshot.BackfillShortIDs()
	_ = s.flushLocked()
	return domain.CloneSkill(s.snapshot.Skills[0]), nil
}

func (s *Store) DeleteSkillForWorkspace(workspaceID, skillID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasBoardLocked(workspaceID) {
		return ErrNotFound
	}
	found := false
	next := make([]domain.Skill, 0, len(s.snapshot.Skills))
	for _, sk := range s.snapshot.Skills {
		if sk.ID == skillID {
			if sk.WorkspaceID != workspaceID {
				return ErrNotFound
			}
			found = true
			continue
		}
		next = append(next, sk)
	}
	if !found {
		return ErrNotFound
	}
	s.snapshot.Skills = next
	return s.flushLocked()
}

// ResetPresetsForWorkspace clears custom workspace-scoped personas/skills for workspaceID
// and resets its board canvas without affecting any other workspace.
func (s *Store) ResetPresetsForWorkspace(workspaceID string) (domain.WorkspaceSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.snapshot.Boards {
		if s.snapshot.Boards[i].ID == workspaceID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return domain.WorkspaceSnapshot{}, ErrNotFound
	}
	prev := s.snapshot.Boards[idx]
	fresh := CreateBlankBoard(prev.Name, prev.ActiveTeamID)
	fresh.ID = prev.ID
	fresh.Subtitle = prev.Subtitle
	fresh.Logo = prev.Logo
	fresh.Archived = prev.Archived
	s.snapshot.Boards[idx] = fresh

	nextPersonas := make([]domain.PersonaProfile, 0, len(s.snapshot.Personas))
	for _, p := range s.snapshot.Personas {
		if p.WorkspaceID != workspaceID {
			nextPersonas = append(nextPersonas, p)
		}
	}
	s.snapshot.Personas = nextPersonas

	nextSkills := make([]domain.Skill, 0, len(s.snapshot.Skills))
	for _, sk := range s.snapshot.Skills {
		if sk.WorkspaceID != workspaceID {
			nextSkills = append(nextSkills, sk)
		}
	}
	s.snapshot.Skills = nextSkills

	s.snapshot.Normalize()
	_ = s.flushLocked()

	cp := cloneSnapshot(s.snapshot)
	cp.Teams = cp.TeamsForWorkspace(workspaceID)
	cp.Personas = cp.PersonasForWorkspace(workspaceID)
	cp.Skills = cp.SkillsForWorkspace(workspaceID)
	for i := range cp.Boards {
		if cp.Boards[i].ID != workspaceID {
			cp.Boards[i] = domain.WorkspaceSummary(cp.Boards[i])
		}
	}
	return cp, nil
}

func (s *Store) hasBoardLocked(workspaceID string) bool {
	if workspaceID == "" {
		return false
	}
	for _, b := range s.snapshot.Boards {
		if b.ID == workspaceID {
			return true
		}
	}
	return false
}

func (s *Store) TeamsForWorkspace(workspaceID string) ([]domain.AgentTeam, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.snapshot.HasBoard(workspaceID) {
		return nil, ErrNotFound
	}
	src := s.snapshot.TeamsForWorkspace(workspaceID)
	out := make([]domain.AgentTeam, len(src))
	for i, t := range src {
		out[i] = domain.CloneTeam(t)
	}
	return out, nil
}

// GetTeamForWorkspace returns the team only if it is allowed in workspaceID (or global).
func (s *Store) GetTeamForWorkspace(workspaceID, teamID string) (domain.AgentTeam, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.snapshot.Teams {
		if t.ID == teamID && t.AllowedIn(workspaceID) {
			return domain.CloneTeam(t), true
		}
	}
	return domain.AgentTeam{}, false
}

// SaveTeamForWorkspace creates or updates a team; see domain.WorkspaceSnapshot.UpsertTeam.
// Missing workspace or team yields ErrNotFound.
func (s *Store) SaveTeamForWorkspace(workspaceID string, team domain.AgentTeam) (domain.AgentTeam, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if team.ID == "" {
		team.ID = "team-" + uuid.NewString()[:8]
	}
	saved, err := s.snapshot.UpsertTeam(workspaceID, team)
	if err != nil {
		if errors.Is(err, domain.ErrTeamNotFound) || errors.Is(err, domain.ErrWorkspaceNotFound) {
			return domain.AgentTeam{}, ErrNotFound
		}
		return domain.AgentTeam{}, err
	}
	_ = s.flushLocked()
	return saved, nil
}

func (s *Store) DeleteTeamForWorkspace(workspaceID, teamID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.snapshot.DeleteTeam(workspaceID, teamID); err != nil {
		return ErrNotFound
	}
	return s.flushLocked()
}

// HasPod reports whether workspaceID's board holds agent node podID. Unlike
// GetPodForWorkspace it does not clone the board, so it is cheap per device frame.
func (s *Store) HasPod(workspaceID, podID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, b := range s.snapshot.Boards {
		if b.ID != workspaceID {
			continue
		}
		for _, n := range b.Nodes {
			if n.Type == "agent" && n.ID == podID {
				return true
			}
		}
		return false
	}
	return false
}

func (s *Store) GetBoard(id string) (domain.Board, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, b := range s.snapshot.Boards {
		if b.ID == id {
			cp := cloneBoard(b)
			if cp.ActiveTeamID != "" {
				owned := false
				for _, t := range s.snapshot.Teams {
					if t.ID == cp.ActiveTeamID && t.AllowedIn(id) {
						owned = true
						break
					}
				}
				if !owned {
					cp.ActiveTeamID = ""
				}
			}
			return cp, true
		}
	}
	return domain.Board{}, false
}

func (s *Store) Mutate(fn func(snap *domain.WorkspaceSnapshot) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.snapshot); err != nil {
		return err
	}
	s.snapshot.BackfillShortIDs()
	return s.flushLocked()
}

func (s *Store) MutateBoard(boardID string, fn func(b *domain.Board, snap *domain.WorkspaceSnapshot) error) (domain.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.snapshot.Boards {
		if s.snapshot.Boards[i].ID == boardID {
			if err := fn(&s.snapshot.Boards[i], &s.snapshot); err != nil {
				return domain.Board{}, err
			}
			s.snapshot.Boards[i].AssignShortIDs()
			_ = s.flushLocked()
			return cloneBoard(s.snapshot.Boards[i]), nil
		}
	}
	return domain.Board{}, ErrNotFound
}

func (s *Store) RemoveDevice(deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]domain.ClientDevice, 0, len(s.snapshot.Devices))
	for _, d := range s.snapshot.Devices {
		if d.ID == deviceID {
			if d.TokenHash != "" {
				delete(s.deviceTokens, d.TokenHash)
			}
			continue
		}
		next = append(next, d)
	}
	s.snapshot.Devices = next
	for i := range s.snapshot.Boards {
		filtered := make([]domain.MountedDirectory, 0, len(s.snapshot.Boards[i].MountedDirectories))
		for _, m := range s.snapshot.Boards[i].MountedDirectories {
			if m.DeviceID != deviceID {
				filtered = append(filtered, m)
			}
		}
		s.snapshot.Boards[i].MountedDirectories = filtered
	}
	return s.flushLocked()
}

// --- File Persistence (Zero-Dependency Local Fallback) ---

type FilePersistence struct {
	path string
}

func NewFilePersistence(path string) *FilePersistence {
	return &FilePersistence{path: path}
}

func (f *FilePersistence) Load(_ context.Context) (*persistedState, error) {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return nil, err
	}
	var st persistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (f *FilePersistence) Save(_ context.Context, st *persistedState) error {
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

func (f *FilePersistence) Close() {}
