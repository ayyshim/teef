package protocol

import (
	"encoding/json"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// Browser WebSocket event types.
const (
	EventSnapshot        = "SNAPSHOT"
	EventNodeUpsert      = "NODE_UPSERT"
	EventNodeDelete      = "NODE_DELETE"
	EventEdgeSync        = "EDGE_SYNC"
	EventTerminalLine    = "TERMINAL_LINE"
	EventGateOpened      = "GATE_OPENED"
	EventGateResolved    = "GATE_RESOLVED"
	EventChatMessage     = "CHAT_MESSAGE"
	EventActivityAppend  = "ACTIVITY_APPEND"
	EventDeviceStatus    = "DEVICE_STATUS"
	EventGoalArchived    = "GOAL_ARCHIVED"
	EventGoalDisbanded   = "GOAL_DISBANDED"
	EventHeatmapTick     = "HEATMAP_TICK"
	EventAttachmentAdded = "ATTACHMENT_ADDED"
	EventBrowserSession  = "BROWSER_SESSION" // hub -> web: a pod's browser session changed
	EventBrowserFrame    = "BROWSER_FRAME"   // hub -> web: live view frame
)

// Device Daemon WebSocket frame types.
const (
	FrameDeviceHello        = "DEVICE_HELLO"
	FrameDeviceHeartbeat    = "DEVICE_HEARTBEAT"
	FrameDispatchJob        = "DISPATCH_JOB"
	FrameSteerPod           = "STEER_POD"
	FrameGateRequested      = "GATE_REQUESTED"
	FrameGateResolved       = "GATE_RESOLVED"
	FrameDiffProduced       = "DIFF_PRODUCED"
	FrameTerminalLine       = "TERMINAL_LINE"
	FrameStepProgress       = "STEP_PROGRESS"
	FrameCancelExecution    = "CANCEL_EXECUTION"
	FrameJobStarted         = "JOB_STARTED"
	FrameJobCompleted       = "JOB_COMPLETED"
	FrameJobFailed          = "JOB_FAILED"
	FrameJobDisbanded       = "JOB_DISBANDED"
	FrameListFilesReq       = "LIST_FILES_REQ"
	FrameListFilesRes       = "LIST_FILES_RES"
	FrameReadFileReq        = "READ_FILE_REQ"
	FrameReadFileRes        = "READ_FILE_RES"
	FrameReadImageReq       = "READ_IMAGE_REQ"
	FrameReadImageRes       = "READ_IMAGE_RES"
	FrameOrchestratorAskReq = "ORCHESTRATOR_ASK_REQ"
	FrameOrchestratorAskRes = "ORCHESTRATOR_ASK_RES"
	FrameBrowserState       = "BROWSER_STATE"       // device -> hub: session state changed
	FrameBrowserFrame       = "BROWSER_FRAME"       // device -> hub: screencast frame
	FrameBrowserControl     = "BROWSER_CONTROL"     // hub -> device: status|takeover|handback|watch|unwatch (request/reply)
	FrameBrowserControlRes  = "BROWSER_CONTROL_RES" // device -> hub reply
	FrameBrowserInput       = "BROWSER_INPUT"       // hub -> device: operator mouse/keyboard event
	FramePing               = "PING"
	FramePong               = "PONG"
)

type BrowserEvent struct {
	Type        string    `json:"type"`
	WorkspaceID string    `json:"workspaceId"`
	Timestamp   time.Time `json:"timestamp"`
	Payload     any       `json:"payload"`
}

type DeviceFrame struct {
	Type        string          `json:"type"`
	RequestID   string          `json:"requestId,omitempty"`
	DeviceID    string          `json:"deviceId,omitempty"`
	JobID       string          `json:"jobId,omitempty"`
	WorkspaceID string          `json:"workspaceId,omitempty"`
	NodeID      string          `json:"nodeId,omitempty"`
	Timestamp   time.Time       `json:"timestamp"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

func NewDeviceFrame(frameType, deviceID, jobID, workspaceID, nodeID string, payload any) (DeviceFrame, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return DeviceFrame{}, err
		}
		raw = b
	}
	return DeviceFrame{
		Type:        frameType,
		DeviceID:    deviceID,
		JobID:       jobID,
		WorkspaceID: workspaceID,
		NodeID:      nodeID,
		Timestamp:   time.Now().UTC(),
		Payload:     raw,
	}, nil
}

type DeviceHelloPayload struct {
	Name            string                   `json:"name"`
	Hostname        string                   `json:"hostname"`
	OS              string                   `json:"os"`
	Location        string                   `json:"location"`
	InstalledClis   []string                 `json:"installedClis"`
	InstalledModels map[string][]string      `json:"installedModels,omitempty"`
	Directories     []domain.DeviceDirectory `json:"directories"`
}

type AttachmentContext struct {
	ID            string `json:"id"`
	ShortID       string `json:"shortId,omitempty"`
	FileName      string `json:"fileName"`
	MimeType      string `json:"mimeType"`
	SizeBytes     int64  `json:"sizeBytes"`
	FilePath      string `json:"filePath,omitempty"`
	ExtractedText string `json:"extractedText,omitempty"`
}

type DispatchJobPayload struct {
	// BrowserTools is set on the device when the job's CLI gets the managed browser; never sent.
	BrowserTools bool `json:"-"`
	// PinnedSystemPrompt is the system prompt of the session's first run, reused on resume so
	// the session keeps the same prompt; set on the device, never sent.
	PinnedSystemPrompt string `json:"-"`
	// AskTool is set on the device when the job's CLI gets the ask_operator tool; never sent.
	AskTool             bool                `json:"-"`
	JobID               string              `json:"jobId"`
	WorkspaceID         string              `json:"workspaceId"`
	NodeID              string              `json:"nodeId"`
	AgentName           string              `json:"agentName"`
	Role                string              `json:"role"`
	CliRuntime          string              `json:"cliRuntime"`
	Model               string              `json:"model,omitempty"`
	EffortLevel         string              `json:"effortLevel"`
	Autonomy            string              `json:"autonomy"`
	WorkingDir          string              `json:"workingDir"`
	Title               string              `json:"title"`
	Prompt              string              `json:"prompt"`
	GoalTitle           string              `json:"goalTitle,omitempty"`
	GoalPrompt          string              `json:"goalPrompt,omitempty"`
	TargetBranch        string              `json:"targetBranch,omitempty"`
	PersonaInstructions string              `json:"personaInstructions"`
	TeamGuardrails      []string            `json:"teamGuardrails,omitempty"`
	SkillChecklists     []string            `json:"skillChecklists"`
	AllowedTools        []string            `json:"allowedTools"`
	SharedMemory        []string            `json:"sharedMemory"`
	Steps               []string            `json:"steps,omitempty"`
	OwnedPaths          []string            `json:"ownedPaths,omitempty"`
	SiblingTasks        []string            `json:"siblingTasks,omitempty"`
	UpstreamHandoffs    []string            `json:"upstreamHandoffs,omitempty"`
	Attachments         []AttachmentContext `json:"attachments,omitempty"`
	SessionID           string              `json:"sessionId,omitempty"`
}

type SteerPodPayload struct {
	Directive    string              `json:"directive"`
	SharedMemory []string            `json:"sharedMemory,omitempty"`
	ResumeJob    *DispatchJobPayload `json:"resumeJob,omitempty"`
}

type GateRequestedPayload struct {
	GateID         string   `json:"gateId"`
	AgentName      string   `json:"agentName"`
	Kind           string   `json:"kind"`
	Title          string   `json:"title"`
	Detail         string   `json:"detail"`
	CommandPreview string   `json:"commandPreview,omitempty"`
	Options        []string `json:"options,omitempty"`
}

type GateResolvedPayload struct {
	GateID      string `json:"gateId"`
	Action      string `json:"action"` // approve | deny | answer
	Resolution  string `json:"resolution"`
	PinToMemory bool   `json:"pinToMemory"`
	// Question is the gate's question, and ResumeJob the pod's current context: teefd resumes
	// the pod with the answer when its run is no longer waiting for one.
	Question  string              `json:"question,omitempty"`
	ResumeJob *DispatchJobPayload `json:"resumeJob,omitempty"`
}

type TerminalLinePayload struct {
	Line domain.TerminalLine `json:"line"`
}

type StepProgressPayload struct {
	StepIndex int    `json:"stepIndex"`
	Label     string `json:"label"`
	Done      bool   `json:"done"`
}

type DiffProducedPayload struct {
	FilePath   string            `json:"filePath"`
	Language   string            `json:"language"`
	Summary    string            `json:"summary"`
	WorkingDir string            `json:"workingDir"`
	Lines      []domain.DiffLine `json:"lines"`
}

type CancelExecutionPayload struct {
	Reason string `json:"reason"`
}

type JobStatusPayload struct {
	Message           string   `json:"message,omitempty"`
	Error             string   `json:"error,omitempty"`
	SessionID         string   `json:"sessionId,omitempty"`
	ResultSummary     string   `json:"resultSummary,omitempty"`
	PermissionDenials []string `json:"permissionDenials,omitempty"`
	// Usage is the run's token use and cost, when the CLI reports it.
	Usage *domain.PodUsage `json:"usage,omitempty"`
}

type ListFilesReqPayload struct {
	Query string `json:"query,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

type FileEntry struct {
	Path    string `json:"path"`
	RelPath string `json:"relPath"`
	Name    string `json:"name"`
	IsDir   bool   `json:"isDir"`
	Root    string `json:"root"`
}

type ListFilesResPayload struct {
	Entries []FileEntry `json:"entries"`
	Error   string      `json:"error,omitempty"`
}

type ReadFileReqPayload struct {
	Path     string `json:"path"`
	MaxBytes int    `json:"maxBytes,omitempty"`
}

type ReadFileResPayload struct {
	Path      string `json:"path"`
	IsDir     bool   `json:"isDir"`
	Content   string `json:"content,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ReadImageReqPayload asks a device for one chunk of a shared-folder image.
type ReadImageReqPayload struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
	Length int    `json:"length"`
}

// ReadImageResPayload carries one chunk plus file metadata. Code is set on failure.
type ReadImageResPayload struct {
	MimeType string `json:"mimeType,omitempty"`
	Size     int64  `json:"size,omitempty"`
	ModTime  int64  `json:"modTime,omitempty"` // unix nanoseconds
	Data     []byte `json:"data,omitempty"`
	Code     string `json:"code,omitempty"` // forbidden|not_found|unsupported_type|too_large|read_failed
	Error    string `json:"error,omitempty"`
}

type OrchestratorAskReqPayload struct {
	SystemPrompt string `json:"systemPrompt"`
	UserPrompt   string `json:"userPrompt"`
	CliRuntime   string `json:"cliRuntime,omitempty"`
	Model        string `json:"model,omitempty"`
	EffortLevel  string `json:"effortLevel,omitempty"`
}

type OrchestratorAskResPayload struct {
	Response   string `json:"response,omitempty"`
	CliRuntime string `json:"cliRuntime,omitempty"`
	Model      string `json:"model,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Browser session states (see browser.State).
const (
	BrowserStateStarting         = "starting"
	BrowserStateAgent            = "agent"
	BrowserStateAwaitingOperator = "awaiting_operator"
	BrowserStateOperator         = "operator"
	BrowserStateClosed           = "closed"
	BrowserStateError            = "error"
)

// BrowserStatus describes one managed-browser session (one per pod).
type BrowserStatus struct {
	SessionID   string    `json:"sessionId"` // equals the pod nodeId
	WorkspaceID string    `json:"workspaceId"`
	NodeID      string    `json:"nodeId"`
	State       string    `json:"state"`
	Reason      string    `json:"reason,omitempty"` // why the agent asked for help
	Error       string    `json:"error,omitempty"`  // set in the error state
	URL         string    `json:"url,omitempty"`
	Title       string    `json:"title,omitempty"`
	Watching    bool      `json:"watching"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// BrowserControlPayload is a hub -> device control request.
type BrowserControlPayload struct {
	Action string `json:"action"` // status | takeover | handback | watch | unwatch
}

// BrowserControlResPayload answers a BrowserControlPayload.
type BrowserControlResPayload struct {
	Status *BrowserStatus `json:"status,omitempty"`
	Error  string         `json:"error,omitempty"`
}

// BrowserFramePayload is one screencast frame (base64 JPEG) in page viewport pixels.
type BrowserFramePayload struct {
	SessionID string `json:"sessionId"`
	Data      string `json:"data"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Seq       int64  `json:"seq"`
}

// BrowserInput is one operator input event relayed to the page (CDP Input.* names).
type BrowserInput struct {
	Type       string  `json:"type"` // mouseMoved | mousePressed | mouseReleased | mouseWheel | keyDown | keyUp | char | insertText
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	Button     string  `json:"button,omitempty"` // left | middle | right
	ClickCount int     `json:"clickCount,omitempty"`
	DeltaX     float64 `json:"deltaX,omitempty"`
	DeltaY     float64 `json:"deltaY,omitempty"`
	Key        string  `json:"key,omitempty"`
	Code       string  `json:"code,omitempty"`
	Text       string  `json:"text,omitempty"`
	KeyCode    int     `json:"keyCode,omitempty"`   // Windows virtual key code, needed for keys like Backspace
	Modifiers  int     `json:"modifiers,omitempty"` // bitmask: 1 alt, 2 ctrl, 4 meta, 8 shift
}
