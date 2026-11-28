package domain

import "time"

type User struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	TOTPSecret  string    `json:"-"`
	TOTPEnabled bool      `json:"totpEnabled"`
	CreatedAt   time.Time `json:"createdAt"`
}

type MagicLink struct {
	TokenHash   string     `json:"tokenHash"`
	Email       string     `json:"email"`
	DisplayName string     `json:"displayName"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	ConsumedAt  *time.Time `json:"consumedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type UserSession struct {
	TokenHash    string    `json:"tokenHash"`
	UserID       string    `json:"userId"`
	TOTPVerified bool      `json:"totpVerified"`
	ExpiresAt    time.Time `json:"expiresAt"`
	CreatedAt    time.Time `json:"createdAt"`
}

type DevicePairingToken struct {
	Code       string     `json:"code"`
	UserID     string     `json:"userId"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	ConsumedAt *time.Time `json:"consumedAt,omitempty"`
}

type DeviceDirectory struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	RepoName string `json:"repoName"`
	Branch   string `json:"branch"`
	Stack    string `json:"stack"`
}

type ClientDevice struct {
	ID              string              `json:"id"`
	UserID          string              `json:"userId,omitempty"`
	Name            string              `json:"name"`
	Hostname        string              `json:"hostname"`
	OS              string              `json:"os"`
	Status          string              `json:"status"`
	Location        string              `json:"location"`
	InstalledClis   []string            `json:"installedClis"`
	InstalledModels map[string][]string `json:"installedModels,omitempty"`
	Directories     []DeviceDirectory   `json:"directories"`
	LastSeen        string              `json:"lastSeen"`
	TokenHash       string              `json:"-"`
}

type MountedDirectory struct {
	DeviceID    string `json:"deviceId"`
	DirectoryID string `json:"directoryId"`
}

type Skill struct {
	ID             string   `json:"id"`
	ShortID        string   `json:"shortId,omitempty"`
	WorkspaceID    string   `json:"workspaceId,omitempty"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Description    string   `json:"description"`
	Triggers       []string `json:"triggers"`
	ChecklistSteps []string `json:"checklistSteps"`
	AllowedTools   []string `json:"allowedTools"`
	Enabled        bool     `json:"enabled"`
	IsPreset       bool     `json:"isPreset,omitempty"`
}

type PersonaProfile struct {
	ID                  string   `json:"id"`
	ShortID             string   `json:"shortId,omitempty"`
	WorkspaceID         string   `json:"workspaceId,omitempty"`
	Name                string   `json:"name"`
	Domain              string   `json:"domain"`
	Archetype           string   `json:"archetype"`
	Tone                string   `json:"tone"`
	Instructions        string   `json:"instructions"`
	RecommendedSkillIDs []string `json:"recommendedSkillIds"`
	DefaultEffort       string   `json:"defaultEffort"`
	IsPreset            bool     `json:"isPreset,omitempty"`
	DefaultCliRuntime   string   `json:"defaultCliRuntime,omitempty"` // e.g. "Claude Code"; empty = no preference
	DefaultModel        string   `json:"defaultModel,omitempty"`      // model alias for DefaultCliRuntime only
}

type TeamMember struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Role               string   `json:"role"`
	Monogram           string   `json:"monogram"`
	AccentHex          string   `json:"accentHex"`
	AvatarURL          string   `json:"avatarUrl,omitempty"`
	PersonaID          string   `json:"personaId,omitempty"`
	CustomInstructions string   `json:"customInstructions,omitempty"`
	SkillIDs           []string `json:"skillIds"`
	CliRuntime         string   `json:"cliRuntime"`
	Model              string   `json:"model,omitempty"`
	EffortLevel        string   `json:"effortLevel"`
	Autonomy           string   `json:"autonomy"`
	PreferredDeviceID  string   `json:"preferredDeviceId,omitempty"`
}

type AgentTeam struct {
	ID      string `json:"id"`
	ShortID string `json:"shortId,omitempty"`
	// WorkspaceID is the legacy single owner. It is only read to migrate old data into
	// AllowedWorkspaceIDs and is cleared afterwards.
	WorkspaceID string `json:"workspaceId,omitempty"`
	// AllowedWorkspaceIDs lists the workspaces the team is available in; empty means global.
	AllowedWorkspaceIDs []string     `json:"allowedWorkspaceIds"`
	Name                string       `json:"name"`
	Domain              string       `json:"domain"`
	Mission             string       `json:"mission"`
	AutonomyPolicy      string       `json:"autonomyPolicy"`
	CollaborationMode   string       `json:"collaborationMode"`
	Members             []TeamMember `json:"members"`
	Guardrails          []string     `json:"guardrails"`
}

type AgentStep struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Done  bool   `json:"done"`
}

type TerminalLine struct {
	ID   string `json:"id"`
	Time string `json:"time"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type DiffLine struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	LineNumber int    `json:"lineNumber"`
	Content    string `json:"content"`
}

type DiffComment struct {
	ID         string `json:"id"`
	LineNumber *int   `json:"lineNumber,omitempty"`
	Author     string `json:"author"`
	Text       string `json:"text"`
	CreatedAt  string `json:"createdAt"`
	Resolved   bool   `json:"resolved"`
}

type MemoryEntry struct {
	ID        string `json:"id"`
	ShortID   string `json:"shortId,omitempty"`
	Text      string `json:"text"`
	Source    string `json:"source"`
	Category  string `json:"category"`
	UpdatedAt string `json:"updatedAt"`
}

type PlannedTask struct {
	ID               string   `json:"id"`
	ShortID          string   `json:"shortId,omitempty"`
	Title            string   `json:"title"`
	Prompt           string   `json:"prompt"`
	OwnerMemberID    string   `json:"ownerMemberId,omitempty"`
	OwnerName        string   `json:"ownerName"`
	OwnerRole        string   `json:"ownerRole,omitempty"`
	CliRuntime       string   `json:"cliRuntime,omitempty"`
	Model            string   `json:"model,omitempty"`
	EffortLevel      string   `json:"effortLevel,omitempty"`
	DeviceID         string   `json:"deviceId,omitempty"`
	DeviceName       string   `json:"deviceName,omitempty"`
	WorkingDir       string   `json:"workingDir,omitempty"`
	Steps            []string `json:"steps,omitempty"`
	OwnedPaths       []string `json:"ownedPaths,omitempty"`
	DependsOn        []string `json:"dependsOn,omitempty"`
	EstimatedSeconds int      `json:"estimatedSeconds,omitempty"`
}

type GoalPlan struct {
	Tasks            []PlannedTask `json:"tasks"`
	EstimatedSeconds int           `json:"estimatedSeconds,omitempty"`
	ApprovedAt       string        `json:"approvedAt,omitempty"`
	ApprovedBy       string        `json:"approvedBy,omitempty"`
	RejectedAt       string        `json:"rejectedAt,omitempty"`
	RejectionNote    string        `json:"rejectionNote,omitempty"`
}

type CloseReview struct {
	Status        string `json:"status"` // "pending_approval" | "approved" | "changes_requested"
	SummaryDocID  string `json:"summaryDocId,omitempty"`
	FilePath      string `json:"filePath,omitempty"`
	Summary       string `json:"summary"`
	GeneratedAt   string `json:"generatedAt"`
	ApprovedAt    string `json:"approvedAt,omitempty"`
	RejectionNote string `json:"rejectionNote,omitempty"`
}

type Attachment struct {
	ID            string `json:"id"`
	ShortID       string `json:"shortId,omitempty"`
	WorkspaceID   string `json:"workspaceId"`
	GoalID        string `json:"goalId,omitempty"`
	PodID         string `json:"podId,omitempty"`
	MessageID     string `json:"messageId,omitempty"`
	Source        string `json:"source"` // "orchestrator_chat" | "agent_chat" | "canvas"
	FileName      string `json:"fileName"`
	MimeType      string `json:"mimeType"`
	SizeBytes     int64  `json:"sizeBytes"`
	StoragePath   string `json:"storagePath,omitempty"`
	DownloadURL   string `json:"downloadUrl"`
	ExtractedText string `json:"extractedText,omitempty"`
	TextTruncated bool   `json:"textTruncated,omitempty"`
	UploadedBy    string `json:"uploadedBy,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

// CanvasNode represents any spatial node on a board (frame, goal, agent, diff, memory, sticky, attachment).
// Using a single flat struct keeps JSON encoding identical to the frontend discriminated union.
// PodUsage is what a pod's CLI runs consumed, as their result events report it. On a pod it
// totals every run (first dispatch plus each resume).
type PodUsage struct {
	Runs             int     `json:"runs,omitempty"`
	Turns            int     `json:"turns,omitempty"`
	CostUSD          float64 `json:"costUsd,omitempty"`
	InputTokens      int64   `json:"inputTokens,omitempty"`
	OutputTokens     int64   `json:"outputTokens,omitempty"`
	CacheReadTokens  int64   `json:"cacheReadTokens,omitempty"`
	CacheWriteTokens int64   `json:"cacheWriteTokens,omitempty"`
}

// AddRun folds one run's usage into the totals.
func (u *PodUsage) AddRun(run PodUsage) {
	u.Runs += max(run.Runs, 1)
	u.Turns += run.Turns
	u.CostUSD += run.CostUSD
	u.InputTokens += run.InputTokens
	u.OutputTokens += run.OutputTokens
	u.CacheReadTokens += run.CacheReadTokens
	u.CacheWriteTokens += run.CacheWriteTokens
}

type CanvasNode struct {
	ID      string  `json:"id"`
	ShortID string  `json:"shortId,omitempty"`
	Type    string  `json:"type"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	ZIndex  int     `json:"zIndex"`

	// Frame fields
	Title      string `json:"title,omitempty"`
	PhaseLabel string `json:"phaseLabel,omitempty"`
	Tone       string `json:"tone,omitempty"`
	CreatedBy  string `json:"createdBy,omitempty"`

	// Goal fields
	Prompt         string       `json:"prompt,omitempty"`
	Status         string       `json:"status,omitempty"`
	SpawnedTaskIDs []string     `json:"spawnedTaskIds,omitempty"`
	TargetBranch   string       `json:"targetBranch,omitempty"`
	Plan           *GoalPlan    `json:"plan,omitempty"`
	CloseReview    *CloseReview `json:"closeReview,omitempty"`

	// Agent fields
	MemberID         string         `json:"memberId,omitempty"`
	PersonaID        string         `json:"personaId,omitempty"`
	PersonaName      string         `json:"personaName,omitempty"`
	Persona          string         `json:"persona,omitempty"`
	RoleLabel        string         `json:"roleLabel,omitempty"`
	Monogram         string         `json:"monogram,omitempty"`
	AccentHex        string         `json:"accentHex,omitempty"`
	AvatarURL        string         `json:"avatarUrl,omitempty"`
	CliRuntime       string         `json:"cliRuntime,omitempty"`
	Model            string         `json:"model,omitempty"`
	EffortLevel      string         `json:"effortLevel,omitempty"`
	DeviceID         string         `json:"deviceId,omitempty"`
	DeviceName       string         `json:"deviceName,omitempty"`
	WorkingDir       string         `json:"workingDir,omitempty"`
	EquippedSkillIDs []string       `json:"equippedSkillIds,omitempty"`
	Summary          string         `json:"summary,omitempty"`
	ElapsedSeconds   int            `json:"elapsedSeconds,omitempty"`
	EstimatedSeconds int            `json:"estimatedSeconds,omitempty"`
	Steps            []AgentStep    `json:"steps,omitempty"`
	Logs             []string       `json:"logs,omitempty"`
	TerminalLines    []TerminalLine `json:"terminalLines,omitempty"`
	FilesTouched     int            `json:"filesTouched,omitempty"`
	PendingGateID    string         `json:"pendingGateId,omitempty"`
	WaitingOn        string         `json:"waitingOn,omitempty"`
	ErrorMessage     string         `json:"errorMessage,omitempty"`
	LastActivityAt   string         `json:"lastActivityAt,omitempty"`
	SessionID        string         `json:"sessionId,omitempty"`
	ResultSummary    string         `json:"resultSummary,omitempty"`
	Usage            *PodUsage      `json:"usage,omitempty"`
	OwnedPaths       []string       `json:"ownedPaths,omitempty"`
	ModifiedFiles    []string       `json:"modifiedFiles,omitempty"`

	// Media fields (type "media"); MediaKind is stamped by the hub from FilePath.
	MediaKind string `json:"mediaKind,omitempty"`

	// Diff fields
	FilePath      string        `json:"filePath,omitempty"`
	Language      string        `json:"language,omitempty"`
	AuthorAgent   string        `json:"authorAgent,omitempty"`
	SourceAgentID string        `json:"sourceAgentId,omitempty"`
	ReviewStatus  string        `json:"reviewStatus,omitempty"`
	Lines         []DiffLine    `json:"lines,omitempty"`
	Comments      []DiffComment `json:"comments,omitempty"`

	// Memory fields
	Entries []MemoryEntry `json:"entries,omitempty"`

	// Sticky fields
	Text   string `json:"text,omitempty"`
	Color  string `json:"color,omitempty"`
	Author string `json:"author,omitempty"`

	// Attachment fields
	AttachmentID string `json:"attachmentId,omitempty"`
	MimeType     string `json:"mimeType,omitempty"`
	SizeBytes    int64  `json:"sizeBytes,omitempty"`
	DownloadURL  string `json:"downloadUrl,omitempty"`
	GoalID       string `json:"goalId,omitempty"`
	PodID        string `json:"podId,omitempty"`
}

type CanvasEdge struct {
	ID       string `json:"id"`
	SourceID string `json:"sourceId"`
	TargetID string `json:"targetId"`
	Kind     string `json:"kind"`
	Label    string `json:"label,omitempty"`
}

type InboxItem struct {
	ID             string   `json:"id"`
	ShortID        string   `json:"shortId,omitempty"`
	NodeID         string   `json:"nodeId"`
	AgentName      string   `json:"agentName"`
	Kind           string   `json:"kind"`
	Title          string   `json:"title"`
	Detail         string   `json:"detail"`
	CommandPreview string   `json:"commandPreview,omitempty"`
	Options        []string `json:"options,omitempty"`
	Status         string   `json:"status"`
	Resolution     string   `json:"resolution,omitempty"`
	CreatedAt      string   `json:"createdAt"`
}

type ActivityItem struct {
	ID        string `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Detail    string `json:"detail"`
	NodeID    string `json:"nodeId,omitempty"`
	Timestamp string `json:"timestamp"`
	Kind      string `json:"kind"`
}

type ChatActionRef struct {
	Label  string `json:"label"`
	NodeID string `json:"nodeId,omitempty"`
}

type ChatMessage struct {
	ID              string          `json:"id"`
	ShortID         string          `json:"shortId,omitempty"`
	Sender          string          `json:"sender"`
	Text            string          `json:"text"`
	Timestamp       string          `json:"timestamp"`
	Category        string          `json:"category,omitempty"`
	GoalID          string          `json:"goalId,omitempty"`
	GoalTitle       string          `json:"goalTitle,omitempty"`
	ParentMessageID string          `json:"parentMessageId,omitempty"`
	IntentTag       string          `json:"intentTag,omitempty"`
	Actions         []ChatActionRef `json:"actions,omitempty"`
	ThinkingSteps   []string        `json:"thinkingSteps,omitempty"`
	AttachmentIDs   []string        `json:"attachmentIds,omitempty"`
}

type ArchivedGoal struct {
	ID          string         `json:"id"`
	Goal        CanvasNode     `json:"goal"`
	ClosedAt    string         `json:"closedAt"`
	TeamName    string         `json:"teamName"`
	SummaryNote string         `json:"summaryNote"`
	Tasks       []CanvasNode   `json:"tasks"`
	Outputs     []CanvasNode   `json:"outputs"`
	Attachments []Attachment   `json:"attachments,omitempty"`
	Edges       []CanvasEdge   `json:"edges"`
	Frame       *CanvasNode    `json:"frame,omitempty"`
	Frames      []CanvasNode   `json:"frames,omitempty"`
	Activities  []ActivityItem `json:"activities"`
	Messages    []ChatMessage  `json:"messages"`
}

type ViewportState struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type Board struct {
	ID                        string             `json:"id"`
	ShortID                   string             `json:"shortId,omitempty"`
	Name                      string             `json:"name"`
	Subtitle                  string             `json:"subtitle"`
	Logo                      string             `json:"logo,omitempty"`
	Archived                  bool               `json:"archived,omitempty"`
	ActiveTeamID              string             `json:"activeTeamId"`
	MountedDirectories        []MountedDirectory `json:"mountedDirectories"`
	Viewport                  ViewportState      `json:"viewport"`
	Nodes                     []CanvasNode       `json:"nodes"`
	Edges                     []CanvasEdge       `json:"edges"`
	InboxItems                []InboxItem        `json:"inboxItems"`
	Activities                []ActivityItem     `json:"activities"`
	ChatMessages              []ChatMessage      `json:"chatMessages"`
	Attachments               []Attachment       `json:"attachments,omitempty"`
	ArchivedGoals             []ArchivedGoal     `json:"archivedGoals,omitempty"`
	OrchestratorThinking      bool               `json:"orchestratorThinking,omitempty"`
	OrchestratorThinkingSteps []string           `json:"orchestratorThinkingSteps,omitempty"`
	SimulationRunning         bool               `json:"simulationRunning"`
	UpdatedAt                 string             `json:"updatedAt"`
}

type SuggestedAgentProfile struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	PersonaID   string   `json:"personaId"`
	PersonaName string   `json:"personaName"`
	SkillIDs    []string `json:"skillIds"`
	CliRuntime  string   `json:"cliRuntime"`
	EffortLevel string   `json:"effortLevel"`
	Reason      string   `json:"reason"`
	ChatCommand string   `json:"chatCommand"`
}

type ContextActionSuggestion struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Prompt     string `json:"prompt"`
	Kind       string `json:"kind"`                 // approval | decision | followup | inquiry | steer | unblock | close | disband
	ActionType string `json:"actionType,omitempty"` // chat | approve_plan | approve_close | resolve_gate
	TargetID   string `json:"targetId,omitempty"`
	Priority   int    `json:"priority,omitempty"`
}

type SuggestionsResponse struct {
	AgentSuggestions  []SuggestedAgentProfile   `json:"agentSuggestions"`
	ActionSuggestions []ContextActionSuggestion `json:"actionSuggestions"`
}

type WorkspaceSnapshot struct {
	Boards   []Board          `json:"boards"`
	Teams    []AgentTeam      `json:"teams"`
	Personas []PersonaProfile `json:"personas"`
	Skills   []Skill          `json:"skills"`
	Devices  []ClientDevice   `json:"devices"`
}

type EmailConfig struct {
	Provider     string `json:"provider"` // "none" | "smtp" | "ses" | "resend" | "postmark"
	FromEmail    string `json:"fromEmail"`
	FromName     string `json:"fromName"`
	SMTPHost     string `json:"smtpHost,omitempty"`
	SMTPPort     string `json:"smtpPort,omitempty"`
	SMTPUser     string `json:"smtpUser,omitempty"`
	SMTPPass     string `json:"smtpPass,omitempty"`
	SESRegion    string `json:"sesRegion,omitempty"`
	SESAccessKey string `json:"sesAccessKey,omitempty"`
	SESSecretKey string `json:"sesSecretKey,omitempty"`
	APIKey       string `json:"apiKey,omitempty"`
}

type DiscordConfig struct {
	Enabled       bool   `json:"enabled"`
	WebhookURL    string `json:"webhookUrl,omitempty"`
	ChannelLabel  string `json:"channelLabel,omitempty"`
	NotifyGoals   bool   `json:"notifyGoals"`
	NotifyGates   bool   `json:"notifyGates"`
	NotifySteer   bool   `json:"notifySteer"`
	NotifyDisband bool   `json:"notifyDisband"`
	NotifyDevice  bool   `json:"notifyDevice"`
}

type OrchestratorConfig struct {
	Provider           string `json:"provider"`                     // "auto" | "device_cli" | "anthropic" | "openai" | "gemini"
	Model              string `json:"model,omitempty"`              // flagship model override
	APIKey             string `json:"apiKey,omitempty"`             // direct LLM provider key
	ClearAPIKey        bool   `json:"clearApiKey,omitempty"`        // transient write-only flag to wipe saved APIKey
	BaseURL            string `json:"baseUrl,omitempty"`            // optional OpenAI-compatible base URL
	CliRuntime         string `json:"cliRuntime,omitempty"`         // "auto" | "Claude Code" | "Antigravity CLI" | ...
	EffortLevel        string `json:"effortLevel,omitempty"`        // "low" | "medium" | "high" | "xhigh" | "max"
	CustomSystemPrompt string `json:"customSystemPrompt,omitempty"` // optional custom steering rules
}

type HubSettings struct {
	Initialized   bool   `json:"initialized"`
	InstanceTitle string `json:"instanceTitle"`
	PublicURL     string `json:"publicUrl"`
	AdminEmail    string `json:"adminEmail"`
	// AllowedEmailDomains limits who can create an account via magic link. Stored normalized; empty allows any email.
	AllowedEmailDomains []string           `json:"allowedEmailDomains,omitempty"`
	Email               EmailConfig        `json:"email"`
	Discord             DiscordConfig      `json:"discord"`
	Orchestrator        OrchestratorConfig `json:"orchestrator"`
}

// MaskedCopy strips raw credentials before returning HubSettings to the browser.
func (h HubSettings) MaskedCopy() map[string]any {
	emailOut := map[string]any{
		"provider":        h.Email.Provider,
		"fromEmail":       h.Email.FromEmail,
		"fromName":        h.Email.FromName,
		"smtpHost":        h.Email.SMTPHost,
		"smtpPort":        h.Email.SMTPPort,
		"smtpUser":        h.Email.SMTPUser,
		"hasSmtpPass":     h.Email.SMTPPass != "",
		"sesRegion":       h.Email.SESRegion,
		"sesAccessKey":    h.Email.SESAccessKey,
		"hasSesSecretKey": h.Email.SESSecretKey != "",
		"hasApiKey":       h.Email.APIKey != "",
	}
	discordOut := map[string]any{
		"enabled":       h.Discord.Enabled,
		"hasWebhookUrl": h.Discord.WebhookURL != "",
		"channelLabel":  h.Discord.ChannelLabel,
		"notifyGoals":   h.Discord.NotifyGoals,
		"notifyGates":   h.Discord.NotifyGates,
		"notifySteer":   h.Discord.NotifySteer,
		"notifyDisband": h.Discord.NotifyDisband,
		"notifyDevice":  h.Discord.NotifyDevice,
	}
	orchProvider := h.Orchestrator.Provider
	if orchProvider == "" {
		orchProvider = "auto"
	}
	orchCLI := h.Orchestrator.CliRuntime
	if orchCLI == "" {
		orchCLI = "auto"
	}
	orchEffort := h.Orchestrator.EffortLevel
	if orchEffort == "" {
		orchEffort = "high"
	}
	orchOut := map[string]any{
		"provider":           orchProvider,
		"model":              h.Orchestrator.Model,
		"hasApiKey":          h.Orchestrator.APIKey != "",
		"baseUrl":            h.Orchestrator.BaseURL,
		"cliRuntime":         orchCLI,
		"effortLevel":        orchEffort,
		"customSystemPrompt": h.Orchestrator.CustomSystemPrompt,
	}
	allowed := make([]string, len(h.AllowedEmailDomains)) // never nil, so JSON is [] not null
	copy(allowed, h.AllowedEmailDomains)
	return map[string]any{
		"initialized":         h.Initialized,
		"instanceTitle":       h.InstanceTitle,
		"publicUrl":           h.PublicURL,
		"adminEmail":          h.AdminEmail,
		"allowedEmailDomains": allowed,
		"email":               emailOut,
		"discord":             discordOut,
		"orchestrator":        orchOut,
	}
}
