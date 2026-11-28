package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ayyshim/teef/backend/internal/domain"
	"github.com/ayyshim/teef/backend/internal/protocol"
)

var ErrNoAIBackend = errors.New("no AI orchestrator backend available")

// ReferencedFileContext holds live file content or directory listing fetched from a paired device.
type ReferencedFileContext struct {
	RawMention string
	DeviceName string
	Path       string
	IsDir      bool
	Content    string
	Truncated  bool
	Error      string
}

type ThinkInput struct {
	Board           domain.Board
	UserText        string
	Teams           []domain.AgentTeam
	Personas        []domain.PersonaProfile
	Skills          []domain.Skill
	Devices         []domain.ClientDevice
	ReferencedFiles []ReferencedFileContext
	Options         Options
}

type AITaskPlan struct {
	MemberName       string   `json:"memberName"`
	Title            string   `json:"title"`
	Prompt           string   `json:"prompt"`
	DeviceHandle     string   `json:"deviceHandle,omitempty"`
	WorkingDir       string   `json:"workingDir,omitempty"`
	Steps            []string `json:"steps,omitempty"`
	OwnedPaths       []string `json:"ownedPaths,omitempty"`
	DependsOn        []string `json:"dependsOn,omitempty"`
	EstimatedSeconds int      `json:"estimatedSeconds,omitempty"`
}

type AIGoalPlan struct {
	Title            string       `json:"title"`
	EstimatedSeconds int          `json:"estimatedSeconds,omitempty"`
	Tasks            []AITaskPlan `json:"tasks"`
}

type AISteerPlan struct {
	TargetMembers []string `json:"targetMembers,omitempty"`
	Directive     string   `json:"directive"`
}

type AIAddMemberPlan struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	PersonaName string `json:"personaName,omitempty"`
	CliRuntime  string `json:"cliRuntime,omitempty"`
	Model       string `json:"model,omitempty"`
	EffortLevel string `json:"effortLevel,omitempty"`
}

type AIMemoryPlan struct {
	Category string `json:"category,omitempty"`
	Text     string `json:"text"`
}

// AIDecision is the structured response returned by the Lead Orchestrator AI model.
type AIDecision struct {
	Reply     string           `json:"reply"`
	IntentTag string           `json:"intentTag,omitempty"`
	Action    string           `json:"action"` // chat | dispatch_goal | dispatch_task | steer_pods | add_member | switch_team | pin_memory | clear_memory | close_goal | disband_goal | disband_task | clear_canvas | approve_all | pause_pods | resume_pods | tidy_board | create_frame | create_sticky | create_media | create_image
	Goal      *AIGoalPlan      `json:"goal,omitempty"`
	Task      *AITaskPlan      `json:"task,omitempty"`
	Steer     *AISteerPlan     `json:"steer,omitempty"`
	AddMember *AIAddMemberPlan `json:"addMember,omitempty"`
	Memory    *AIMemoryPlan    `json:"memory,omitempty"`
	TargetID  string           `json:"targetId,omitempty"`
	TargetIDs []string         `json:"targetIds,omitempty"`
}

type ThinkMeta struct {
	Backend string // e.g. "Anthropic · claude-opus-4-1" or "ashimmac.local · Claude Code (opus)"
}

// DeviceAskFunc executes an orchestrator prompt on a connected teefd client device.
type DeviceAskFunc func(ctx context.Context, req protocol.OrchestratorAskReqPayload) (protocol.OrchestratorAskResPayload, string, error)

// Think invokes the configured AI backend (direct LLM API or connected teefd CLI) to reason over the workspace.
func Think(
	ctx context.Context,
	cfg domain.OrchestratorConfig,
	input ThinkInput,
	deviceAsk DeviceAskFunc,
) (AIDecision, ThinkMeta, error) {
	systemPrompt, userPrompt := BuildOrchestratorPrompts(cfg, input)
	raw, meta, err := invokeAIModel(ctx, cfg, systemPrompt, userPrompt, deviceAsk)
	if err != nil {
		return AIDecision{}, meta, err
	}
	decision := ParseAIDecision(raw)
	return decision, meta, nil
}

// DescribeBackend returns a human-readable label for the AI backend that will execute the next Orchestrator turn.
func DescribeBackend(cfg domain.OrchestratorConfig, devices []domain.ClientDevice) string {
	provider, _, model, baseURL := resolveDirectProvider(cfg)
	switch provider {
	case "anthropic":
		return "Anthropic · " + model
	case "openai":
		if baseURL != "" {
			return "OpenAI-Compatible · " + model
		}
		return "OpenAI · " + model
	case "gemini":
		return "Gemini · " + model
	default:
		cli := strings.TrimSpace(cfg.CliRuntime)
		if cli == "" || strings.EqualFold(cli, "auto") {
			cli = "Auto CLI"
		}
		devName := "paired device"
		for _, d := range devices {
			if d.Status == "online" && len(d.InstalledClis) > 0 {
				devName = d.Name
				break
			}
		}
		if model != "" {
			return fmt.Sprintf("%s · %s (%s)", devName, cli, model)
		}
		return fmt.Sprintf("%s · %s", devName, cli)
	}
}

// TestBrain runs a quick diagnostic prompt against the configured AI Orchestrator backend.
func TestBrain(
	ctx context.Context,
	cfg domain.OrchestratorConfig,
	deviceAsk DeviceAskFunc,
) (string, ThinkMeta, error) {
	sys := "You are Teef's Lead Orchestrator. Respond in one short sentence confirming you are online and ready."
	user := "Status check: confirm you are online."
	raw, meta, err := invokeAIModel(ctx, cfg, sys, user, deviceAsk)
	if err != nil {
		return "", meta, err
	}
	return strings.TrimSpace(raw), meta, nil
}

func resolveDirectProvider(cfg domain.OrchestratorConfig) (provider, apiKey, model, baseURL string) {
	p := strings.ToLower(strings.TrimSpace(cfg.Provider))
	key := strings.TrimSpace(cfg.APIKey)
	model = strings.TrimSpace(cfg.Model)
	baseURL = strings.TrimSpace(cfg.BaseURL)

	switch p {
	case "anthropic":
		if key == "" {
			key = strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY"))
		}
		if model == "" {
			model = "claude-opus-4-1"
		}
		return "anthropic", key, model, baseURL
	case "openai":
		if key == "" {
			key = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
		}
		if model == "" {
			model = "gpt-5"
		}
		return "openai", key, model, baseURL
	case "gemini":
		if key == "" {
			key = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
		}
		if model == "" {
			model = "gemini-2.5-pro"
		}
		return "gemini", key, model, baseURL
	case "device_cli":
		return "device_cli", "", model, ""
	}

	// Auto mode: check saved key first, then env keys, then device_cli
	if key != "" {
		lowerM := strings.ToLower(model)
		if baseURL != "" || strings.HasPrefix(key, "sk-proj-") || strings.HasPrefix(key, "sk-or-") || strings.HasPrefix(lowerM, "gpt") || strings.HasPrefix(lowerM, "o1") || strings.HasPrefix(lowerM, "o3") || strings.HasPrefix(lowerM, "o4") {
			if model == "" {
				model = "gpt-5"
			}
			return "openai", key, model, baseURL
		}
		if strings.HasPrefix(key, "sk-ant-") || strings.Contains(lowerM, "claude") {
			if model == "" {
				model = "claude-opus-4-1"
			}
			return "anthropic", key, model, baseURL
		}
		if strings.HasPrefix(key, "AIza") || strings.Contains(lowerM, "gemini") {
			if model == "" {
				model = "gemini-2.5-pro"
			}
			return "gemini", key, model, baseURL
		}
		if model == "" {
			model = "gpt-5"
		}
		return "openai", key, model, baseURL
	}
	if envKey := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); envKey != "" {
		if model == "" {
			model = "claude-opus-4-1"
		}
		return "anthropic", envKey, model, ""
	}
	if envKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); envKey != "" {
		if model == "" {
			model = "gemini-2.5-pro"
		}
		return "gemini", envKey, model, ""
	}
	if envKey := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); envKey != "" {
		if model == "" {
			model = "gpt-5"
		}
		return "openai", envKey, model, baseURL
	}
	return "device_cli", "", model, ""
}

func invokeAIModel(
	ctx context.Context,
	cfg domain.OrchestratorConfig,
	systemPrompt, userPrompt string,
	deviceAsk DeviceAskFunc,
) (string, ThinkMeta, error) {
	provider, apiKey, model, baseURL := resolveDirectProvider(cfg)

	switch provider {
	case "anthropic":
		if apiKey == "" {
			return "", ThinkMeta{}, errors.New("Anthropic API key is not configured")
		}
		raw, err := callAnthropic(ctx, apiKey, model, systemPrompt, userPrompt)
		return raw, ThinkMeta{Backend: "Anthropic · " + model}, err

	case "openai":
		if apiKey == "" && baseURL == "" {
			return "", ThinkMeta{}, errors.New("OpenAI API key is not configured")
		}
		raw, err := callOpenAI(ctx, apiKey, baseURL, model, systemPrompt, userPrompt)
		label := "OpenAI"
		if baseURL != "" {
			label = "OpenAI-Compatible"
		}
		return raw, ThinkMeta{Backend: label + " · " + model}, err

	case "gemini":
		if apiKey == "" {
			return "", ThinkMeta{}, errors.New("Gemini API key is not configured")
		}
		raw, err := callGemini(ctx, apiKey, model, systemPrompt, userPrompt)
		return raw, ThinkMeta{Backend: "Gemini · " + model}, err

	default:
		if deviceAsk == nil {
			return "", ThinkMeta{}, ErrNoAIBackend
		}
		effort := strings.TrimSpace(cfg.EffortLevel)
		res, devName, err := deviceAsk(ctx, protocol.OrchestratorAskReqPayload{
			SystemPrompt: systemPrompt,
			UserPrompt:   userPrompt,
			CliRuntime:   strings.TrimSpace(cfg.CliRuntime),
			Model:        model,
			EffortLevel:  effort,
		})
		if err != nil {
			return "", ThinkMeta{}, err
		}
		if res.Error != "" {
			return "", ThinkMeta{}, errors.New(res.Error)
		}
		backendLabel := devName
		if res.CliRuntime != "" {
			backendLabel += " · " + res.CliRuntime
		}
		if res.Model != "" {
			backendLabel += " (" + res.Model + ")"
		}
		return res.Response, ThinkMeta{Backend: backendLabel}, nil
	}
}

func callAnthropic(ctx context.Context, apiKey, model, systemPrompt, userPrompt string) (string, error) {
	body := map[string]any{
		"model":      model,
		"max_tokens": 2048,
		"system":     systemPrompt,
		"messages": []map[string]string{
			{"role": "user", "content": userPrompt},
		},
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(rawBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("anthropic HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", err
	}
	var parts []string
	for _, c := range parsed.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n")), nil
}

func callOpenAI(ctx context.Context, apiKey, baseURL, model, systemPrompt, userPrompt string) (string, error) {
	endpoint := strings.TrimRight(baseURL, "/")
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1"
	}
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	body := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("openai HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("empty response from OpenAI")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func callGemini(ctx context.Context, apiKey, model, systemPrompt, userPrompt string) (string, error) {
	endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)
	body := map[string]any{
		"system_instruction": map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": userPrompt}}},
		},
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 {
		return "", errors.New("empty response from Gemini")
	}
	var parts []string
	for _, p := range parsed.Candidates[0].Content.Parts {
		if p.Text != "" {
			parts = append(parts, p.Text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n")), nil
}

// BuildOrchestratorPrompts builds the system prompt and full workspace context for the AI Orchestrator.
func BuildOrchestratorPrompts(cfg domain.OrchestratorConfig, in ThinkInput) (string, string) {
	var sys strings.Builder
	sys.WriteString(`You are Teef's Lead Orchestrator — the smartest systems architect, engineering lead, and multi-agent coordinator in the workspace.
You coordinate human Operators, specialized AI team members, paired client devices, shared folders, and live canvas pods.

CRITICAL DECISION RULES:
1. DEFAULT TO CONVERSATION ("action": "chat").
   - Greetings ("hi", "hello", "hey"), casual remarks, questions, brainstorming, code/file explanations, architectural reviews, status inquiries, and planning discussions MUST use "action": "chat" and NEVER create goals or start agents.
   - If the Operator mentions a file/folder via @device>/path and asks about it or wants to discuss it, read the provided file contents below and answer deeply in "chat" without dispatching agents.
   - If the Operator discusses a big/open-ended idea without explicitly asking you to execute yet, propose a sharp, concrete plan (which team members would do what) using "action": "chat" and "intentTag": "Plan", and ask whether to dispatch it.
2. ONLY MUTATE OR DISPATCH WHEN EXPLICITLY INSTRUCTED OR APPROVED.
   - Use "dispatch_goal" or "dispatch_task" ONLY when the Operator clearly asks to build, implement, fix, refactor, test, review/audit as a task, run, start, dispatch, or approves a plan you just proposed (e.g., "yes, go ahead", "dispatch it", "run that").
   - When dispatching, decompose smart, role-specific tasks tailored to the ACTUAL members in the Active Team roster, using real shared directories from the paired devices.
   - ONE GOAL PER REQUEST: "dispatch_goal" only creates a plan that waits for the Operator's approval; it never approves a plan or starts pods, so never claim it does. If the Operator refines or answers questions about a goal that is still awaiting plan approval (status=plan), do NOT create another goal. Return "dispatch_goal" with the full revised plan and set "targetId" to that goal's id; it is revised in place. Two goals for the same work run in parallel on the same branch and overwrite each other.
   - For "close_goal" and "disband_goal", always set "targetId" to the goal's id. If several goals are on the board and it is unclear which one the Operator means, ask in "chat" instead of guessing.
   - BROWSER WORK: Claude Code pods have a managed browser that the Operator can watch live and take over (teef-browser tools: navigate, click, type, read, eval, screenshot saved to a PNG path, viewport size, and request_help for logins, CAPTCHA or 2FA). For browsing, checking a running web app, or capturing screenshots, assign a Claude Code member and tell them to use the teef-browser tools. Never write "use Playwright", Puppeteer, Selenium or a local Chrome into a brief for that work; only a project's own automated test suite may use those.
   - PARALLEL OWNERSHIP & DEPENDENCIES:
     * Maximize parallelism and speed: launch independent backend, frontend, docs, or discovery tasks IN PARALLEL with disjoint "ownedPaths" instead of blocking the whole team behind one slow monolithic discovery pod.
     * Only use "dependsOn": ["<Upstream MemberName or Task Title>"] when a task genuinely requires an earlier pod's completed output (e.g. final QA or merging separate audit reports). Keep every pod's prompt focused with concrete files/directories so each finishes fast (1-4 min).
   - If the Operator is replying inside a thread (threadReply=true), answer in "chat" unless they explicitly ask to execute a command.
3. BE VERBOSE, TRANSPARENT, AND INSIGHTFUL ABOUT GOALS & TASKS — AND ESTIMATE TIME.
   - Never fabricate file contents, diffs, or agent outputs that are not in the workspace context below.
   - If a needed team member or shared folder is missing, explain clearly what is missing and offer to add the member or share a folder.
   - VERBOSE GOAL & TASK REPORTING:
     * When dispatching a goal or task ("dispatch_goal" / "dispatch_task"), give a clear, thorough execution brief in your reply: list every assigned agent (name, role, CLI/model), their exact objective, owned file scope, dependencies ("running now" vs "queued waiting on X"), planned steps, and estimated duration.
     * Whenever the Operator asks what's going on, asks for status, or discusses active goals/tasks, give a detailed live breakdown of EVERY goal and task pod: current status, elapsed vs estimate, steps done/total (%), remaining steps, files touched, latest live CLI action from "Recent CLI output", any waiting/stuck/error blockers, and result summaries of completed pods.
   - EXECUTION PERMISSIONS:
     * Paired teefd devices ALREADY grant agents non-interactive file-write and local shell execution rights inside authorized shared folders (for Claude Code, Antigravity CLI, Codex, etc.). NEVER ask the Operator to enable/grant shell or file-write permissions for a CLI. Agents execute everything locally autonomously and only escalate genuinely important product, architectural, or irreversible decisions (such as git push, destructive deletes, breaking API changes, or production deploys).
   - CANVAS & CLEANUP CONTROL:
     * When asked to "clear canvas", "wipe board", "clean up finished pods", or remove multiple independent task pods, ALWAYS act directly using "clear_canvas" (clears all goals, agent pods — including standalone task pods — diffs, frames, and stickies; keeps Shared Team Memory unless targetId="include_memory") or "disband_task" (accepts a single targetId, "all", "done", or targetIds: ["id-1", "id-2"]).
     * To show files from a shared folder on the canvas, use "create_media" with "targetIds" set to the files (@device>/abs/path, or an absolute path inside a shared folder; at most 12). Images, SVG, video, audio, PDF and text/code render inline; any other file shows as a file card. Set "targetId" to a frame title to place them in that frame (created if missing). "create_image" is an older name for the same action.
     * When asked to remove or clear notes from Shared Team Memory, use "clear_memory" (targetId="" clears all memory entries; targetId="<phrase>" removes matching entries).
   - TIME ESTIMATION:
     * When proposing a plan ("intentTag": "Plan") or dispatching ("dispatch_goal" / "dispatch_task"), ALWAYS include realistic "estimatedSeconds" per task (typically 60-180s for focused audits/docs/edits, 180-420s for multi-file features/refactors/tests, factoring in CLI model & effort) and total goal "estimatedSeconds" (parallel max + overhead, or sequential sum), and mention the ETA in your reply.
     * When asked how long an active goal or task will take (ETA), ALWAYS provide a concrete, data-grounded remaining time range (e.g. "~1-3 min remaining") using each pod's elapsed time, initial estimate, steps done/total, files touched, recent terminal output, last activity time, and completed-pod timing benchmarks in the context below. Briefly state the basis (and flag if a pod is stuck, errored, or waiting on a gate).

OUTPUT FORMAT:
Return ONLY a single valid JSON object (no markdown fences or commentary outside the JSON) matching this schema:
{
  "reply": "Your clear, helpful response to the Operator.",
  "intentTag": "Chat | Plan | Goal | Task | Steering | Team | Memory | Control | Workspace | Archive | Disband",
  "action": "chat | dispatch_goal | dispatch_task | steer_pods | add_member | switch_team | pin_memory | clear_memory | close_goal | disband_goal | disband_task | clear_canvas | approve_all | pause_pods | resume_pods | tidy_board | create_frame | create_sticky | create_media | create_image",
  "goal": {
    "title": "Short goal title (only for dispatch_goal)",
    "estimatedSeconds": 240,
    "tasks": [
      {
        "memberName": "Exact member name from Active Team",
        "title": "Focused task title",
        "prompt": "Detailed, actionable prompt referencing exact file paths",
        "deviceHandle": "optional paired device name",
        "workingDir": "optional shared folder path on that device",
        "steps": ["Concrete step 1", "Concrete step 2", "Concrete step 3"],
        "ownedPaths": ["optional/relative/path/this-pod-owns"],
        "dependsOn": ["optional upstream MemberName or Task Title"],
        "estimatedSeconds": 180
      }
    ]
  },
  "task": {
    "memberName": "Exact member name (only for dispatch_task)",
    "title": "Focused task title",
    "prompt": "Detailed actionable prompt",
    "deviceHandle": "optional device name",
    "workingDir": "optional shared folder path",
    "steps": ["Step 1", "Step 2"],
    "ownedPaths": ["optional/relative/path"],
    "estimatedSeconds": 180
  },
  "steer": {
    "targetMembers": ["optional agent names; empty = all running"],
    "directive": "Clear mid-flight steering directive (only for steer_pods)"
  },
  "addMember": {
    "name": "Member name (only for add_member)",
    "role": "Role title",
    "personaName": "Optional matching Library persona name",
    "cliRuntime": "Optional CLI runtime",
    "model": "Optional model ID",
    "effortLevel": "low | medium | high | max"
  },
  "memory": {
    "category": "Decision | Convention | Constraint",
    "text": "Rule to pin to Shared Team Memory (only for pin_memory)"
  },
  "targetId": "Optional target name/id (team name for switch_team, id of the status=plan goal to revise for dispatch_goal, goal id/title for close/disband_goal, agent name/id/'all'/'done' for disband_task, 'include_memory' for clear_canvas, phrase or empty for clear_memory, title for create_frame, text for create_sticky, optional frame title to place files in for create_media/create_image)",
  "targetIds": ["Optional list of multiple node/pod ids or member names for disband_task; for create_media/create_image, files as @device>/abs/path or an absolute path inside a shared folder"]
}`)
	if extra := strings.TrimSpace(cfg.CustomSystemPrompt); extra != "" {
		sys.WriteString("\n\nOPERATOR CUSTOM INSTRUCTIONS:\n")
		sys.WriteString(extra)
	}

	var user strings.Builder
	fmt.Fprintf(&user, "WORKSPACE: %s", in.Board.Name)
	if in.Board.Subtitle != "" {
		fmt.Fprintf(&user, " — %s", in.Board.Subtitle)
	}
	user.WriteString("\n")
	if in.Options.ReplyToMessageID != "" {
		user.WriteString("MODE: Threaded reply to an earlier message (threadReply=true).\n")
	}
	var boardGoals []domain.CanvasNode
	for _, n := range in.Board.Nodes {
		if n.Type == "goal" {
			boardGoals = append(boardGoals, n)
		}
	}
	if g := goalByRef(boardGoals, in.Options.GoalID); g != nil {
		fmt.Fprintf(&user, "GOAL CONTEXT: The Operator is writing in the thread of goal %s (%q, status=%s).\n", g.ID, g.Title, g.Status)
	} else {
		user.WriteString("GOAL CONTEXT: none. This message is not about any particular goal unless it names one.\n")
	}

	// Active Team & Roster
	scopedTeams := filterTeamsForBoard(in.Teams, in.Board.ID)
	activeTeam := findTeam(scopedTeams, in.Board.ActiveTeamID)
	if activeTeam != nil {
		fmt.Fprintf(&user, "\nACTIVE TEAM: %s (%s) — Mission: %s\n", activeTeam.Name, activeTeam.Domain, activeTeam.Mission)
		if len(activeTeam.Guardrails) > 0 {
			fmt.Fprintf(&user, "Guardrails: %s\n", strings.Join(activeTeam.Guardrails, "; "))
		}
		if len(activeTeam.Members) == 0 {
			user.WriteString("Members: (none yet)\n")
		} else {
			user.WriteString("Members:\n")
			for _, m := range activeTeam.Members {
				pName := findPersonaName(in.Personas, m.PersonaID)
				model := m.Model
				if model == "" {
					model = "default"
				}
				fmt.Fprintf(&user, "- %s | Role: %s | CLI: %s (%s, effort=%s) | Persona: %s\n",
					m.Name, m.Role, m.CliRuntime, model, m.EffortLevel, pName)
			}
		}
	} else {
		user.WriteString("\nACTIVE TEAM: (none configured yet)\n")
	}

	if len(scopedTeams) > 1 {
		var tNames []string
		for _, t := range scopedTeams {
			tNames = append(tNames, fmt.Sprintf("%s (%s, %d members)", t.Name, t.Domain, len(t.Members)))
		}
		fmt.Fprintf(&user, "WORKSPACE TEAMS: %s\n", strings.Join(tNames, "; "))
	}

	// Paired Devices & Shared Folders
	user.WriteString("\nPAIRED DEVICES & SHARED FOLDERS:\n")
	if len(in.Devices) == 0 {
		user.WriteString("- (none paired yet)\n")
	} else {
		mountedSet := make(map[string]bool)
		for _, m := range in.Board.MountedDirectories {
			mountedSet[m.DeviceID+":"+m.DirectoryID] = true
		}
		for _, d := range in.Devices {
			fmt.Fprintf(&user, "- %s (%s, status=%s, CLIs=[%s])\n",
				d.Name, d.OS, d.Status, strings.Join(d.InstalledClis, ", "))
			if len(d.Directories) == 0 {
				user.WriteString("  Shared folders: (none — user must run `teefd share <path>` on device)\n")
			}
			for _, dir := range d.Directories {
				mounted := ""
				if mountedSet[d.ID+":"+dir.ID] {
					mounted = " [MOUNTED]"
				}
				fmt.Fprintf(&user, "  * %s (%s)%s\n", dir.Path, dir.RepoName, mounted)
			}
		}
	}

	// Active Canvas State (Goals, Pods, Diffs, Notes, Attachments, Inbox, Memory)
	var goals, agents, diffs, memories, stickies []domain.CanvasNode
	for _, n := range in.Board.Nodes {
		switch n.Type {
		case "goal":
			goals = append(goals, n)
		case "agent":
			agents = append(agents, n)
		case "diff":
			diffs = append(diffs, n)
		case "memory":
			memories = append(memories, n)
		case "sticky":
			stickies = append(stickies, n)
		}
	}
	user.WriteString("\nCANVAS STATE (CURRENT TIME: " + clockTime() + "):\n")
	if len(goals) == 0 && len(agents) == 0 && len(diffs) == 0 && len(stickies) == 0 && len(in.Board.Attachments) == 0 {
		user.WriteString("- Canvas is currently clean (no active goals, agent pods, or diffs).\n")
	}
	for _, g := range goals {
		estPart := ""
		if g.EstimatedSeconds > 0 {
			estPart = fmt.Sprintf(", initialEst=%s", formatSecs(g.EstimatedSeconds))
		}
		tag := g.ID
		if g.ShortID != "" {
			tag = "@g:" + g.ShortID + " / " + g.ID
		}
		fmt.Fprintf(&user, "- Goal [%s]: %s (status=%s, pods=%d%s)\n", tag, g.Title, g.Status, len(g.SpawnedTaskIDs), estPart)
		if g.Status == "plan" && g.Plan != nil {
			fmt.Fprintf(&user, "    Pending plan approval (%d planned tasks, ETA %s):\n", len(g.Plan.Tasks), formatSecs(g.Plan.EstimatedSeconds))
			for i, pt := range g.Plan.Tasks {
				fmt.Fprintf(&user, "      %d. %s — Owner: %s (%s), ETA %s\n", i+1, pt.Title, pt.OwnerName, pt.OwnerRole, formatSecs(pt.EstimatedSeconds))
			}
		}
		if g.CloseReview != nil {
			fmt.Fprintf(&user, "    Close review: status=%s, summaryDoc=%s (%s)\n", g.CloseReview.Status, g.CloseReview.SummaryDocID, g.CloseReview.FilePath)
		}
	}

	var completedDurations []int
	for _, a := range agents {
		doneSteps := 0
		var pendingLabels []string
		for _, st := range a.Steps {
			if st.Done {
				doneSteps++
			} else {
				pendingLabels = append(pendingLabels, st.Label)
			}
		}
		if (a.Status == "done" || a.Status == "approved") && a.ElapsedSeconds > 0 {
			completedDurations = append(completedDurations, a.ElapsedSeconds)
		}
		lastLog := ""
		if len(a.Logs) > 0 {
			lastLog = a.Logs[len(a.Logs)-1]
		}
		estStr := "none"
		if a.EstimatedSeconds > 0 {
			estStr = formatSecs(a.EstimatedSeconds)
		}
		pct := 0
		if len(a.Steps) > 0 {
			pct = (doneSteps * 100) / len(a.Steps)
		}
		podTag := a.ID
		if a.ShortID != "" {
			podTag = "@t:" + a.ShortID + " / " + a.ID
		}
		fmt.Fprintf(&user, "- Agent Pod [%s]: %s (%s) — %q | status=%s | elapsed=%s | est=%s | steps=%d/%d (%d%%) | filesTouched=%d | cli=%s/%s/%s | device=%s dir=%s",
			podTag, a.Persona, a.RoleLabel, a.Title, a.Status,
			formatSecs(a.ElapsedSeconds), estStr, doneSteps, len(a.Steps), pct,
			a.FilesTouched, a.CliRuntime, a.Model, a.EffortLevel, a.DeviceName, a.WorkingDir)
		if a.LastActivityAt != "" {
			fmt.Fprintf(&user, " | lastActivity=%s", a.LastActivityAt)
		}
		if a.WaitingOn != "" {
			fmt.Fprintf(&user, " | waitingOn=%q", a.WaitingOn)
		}
		if a.ErrorMessage != "" {
			fmt.Fprintf(&user, " | error=%q", a.ErrorMessage)
		}
		if len(a.OwnedPaths) > 0 {
			fmt.Fprintf(&user, " | owns=[%s]", strings.Join(a.OwnedPaths, ", "))
		}
		if lastLog != "" {
			fmt.Fprintf(&user, " | latest=%q", lastLog)
		}
		user.WriteString("\n")
		if a.ResultSummary != "" {
			sum := strings.TrimSpace(a.ResultSummary)
			if len(sum) > 480 {
				sum = sum[:480] + "…"
			}
			fmt.Fprintf(&user, "    Result summary: %s\n", strings.ReplaceAll(sum, "\n", " "))
		}
		if len(pendingLabels) > 0 && a.Status != "done" && a.Status != "approved" {
			fmt.Fprintf(&user, "    Remaining steps: %s\n", strings.Join(pendingLabels, " -> "))
		}
		if len(a.TerminalLines) > 0 && a.Status != "done" && a.Status != "approved" {
			start := len(a.TerminalLines) - 3
			if start < 0 {
				start = 0
			}
			var recent []string
			for _, tl := range a.TerminalLines[start:] {
				txt := tl.Text
				if len(txt) > 120 {
					txt = txt[:120] + "…"
				}
				recent = append(recent, fmt.Sprintf("[%s %s] %s", tl.Time, tl.Kind, txt))
			}
			fmt.Fprintf(&user, "    Recent CLI output: %s\n", strings.Join(recent, " | "))
		}
	}
	for _, arch := range in.Board.ArchivedGoals {
		for _, t := range arch.Tasks {
			if t.ElapsedSeconds > 0 {
				completedDurations = append(completedDurations, t.ElapsedSeconds)
			}
		}
	}
	if len(completedDurations) > 0 {
		sum, minD, maxD := 0, completedDurations[0], completedDurations[0]
		for _, d := range completedDurations {
			sum += d
			if d < minD {
				minD = d
			}
			if d > maxD {
				maxD = d
			}
		}
		avg := sum / len(completedDurations)
		fmt.Fprintf(&user, "- Completed Pod Timing Benchmarks (%d completed pods): avg=%s, min=%s, max=%s\n",
			len(completedDurations), formatSecs(avg), formatSecs(minD), formatSecs(maxD))
	}
	for _, d := range diffs {
		dTag := d.ID
		if d.ShortID != "" {
			dTag = "@o:" + d.ShortID + " / " + d.ID
		}
		fmt.Fprintf(&user, "- Output [%s]: %s by %s (status=%s) — %s\n", dTag, d.FilePath, d.AuthorAgent, d.ReviewStatus, d.Summary)
	}
	for _, st := range stickies {
		nTag := st.ID
		if st.ShortID != "" {
			nTag = "@n:" + st.ShortID + " / " + st.ID
		}
		txt := strings.ReplaceAll(strings.TrimSpace(st.Text), "\n", " ")
		if len(txt) > 160 {
			txt = txt[:160] + "…"
		}
		fmt.Fprintf(&user, "- Sticky Note [%s]: %s\n", nTag, txt)
	}
	for _, att := range in.Board.Attachments {
		aTag := att.ID
		if att.ShortID != "" {
			aTag = "@a:" + att.ShortID + " / " + att.ID
		}
		extra := ""
		if att.StoragePath != "" {
			extra = " | path=" + att.StoragePath
		}
		if att.GoalID != "" {
			extra += " | goal=" + att.GoalID
		}
		if att.PodID != "" {
			extra += " | pod=" + att.PodID
		}
		fmt.Fprintf(&user, "- Attachment [%s]: %s (%s, %d bytes%s)\n", aTag, att.FileName, att.MimeType, att.SizeBytes, extra)
		if txt := strings.TrimSpace(att.ExtractedText); txt != "" {
			if len(txt) > 600 {
				txt = txt[:600] + "…"
			}
			fmt.Fprintf(&user, "    Excerpt: %s\n", strings.ReplaceAll(txt, "\n", " "))
		}
	}
	for _, item := range in.Board.InboxItems {
		if item.Status == "open" {
			fmt.Fprintf(&user, "- Open Inbox Gate [%s] (%s): %s — %s\n", item.ID, item.AgentName, item.Title, item.Detail)
		}
	}
	for _, m := range memories {
		for i, e := range m.Entries {
			if i >= 6 {
				break
			}
			fmt.Fprintf(&user, "- Shared Memory [%s]: %s\n", e.Category, e.Text)
		}
	}

	// Available Library Personas (names only, compact)
	if len(in.Personas) > 0 {
		var pNames []string
		for i, p := range in.Personas {
			if i >= 64 {
				break
			}
			pNames = append(pNames, p.Name)
		}
		fmt.Fprintf(&user, "\nLIBRARY PERSONAS: %s\n", strings.Join(pNames, ", "))
	}

	// Referenced @device>/path live file contents
	if len(in.ReferencedFiles) > 0 {
		user.WriteString("\nREFERENCED FILES/FOLDERS (live from paired device):\n")
		for _, rf := range in.ReferencedFiles {
			kind := "FILE"
			if rf.IsDir {
				kind = "DIRECTORY"
			}
			fmt.Fprintf(&user, "=== %s: %s (on %s) ===\n", kind, rf.Path, rf.DeviceName)
			if rf.Error != "" {
				fmt.Fprintf(&user, "[Error reading path: %s]\n", rf.Error)
				continue
			}
			user.WriteString(rf.Content)
			if !strings.HasSuffix(rf.Content, "\n") {
				user.WriteString("\n")
			}
			if rf.Truncated {
				user.WriteString("[... truncated ...]\n")
			}
		}
	}

	// Attachments sent directly with this Operator message
	if len(in.Options.AttachmentIDs) > 0 {
		attSet := make(map[string]bool, len(in.Options.AttachmentIDs))
		for _, id := range in.Options.AttachmentIDs {
			attSet[id] = true
		}
		var attached []domain.Attachment
		for _, a := range in.Board.Attachments {
			if attSet[a.ID] || (a.ShortID != "" && attSet[a.ShortID]) {
				attached = append(attached, a)
			}
		}
		if len(attached) > 0 {
			user.WriteString("\nATTACHED FILES IN THIS MESSAGE:\n")
			for _, a := range attached {
				em := populateAttachmentMention(EntityMention{Raw: "@a:" + a.ShortID, Prefix: "a", Kind: "attachment"}, a, in.Board.Nodes)
				fmt.Fprintf(&user, "=== @a:%s (%s) ===\n%s\n", a.ShortID, a.FileName, em.Content)
			}
		}
	}

	// Referenced @t:ID / @n:ID / @o:ID / @a:ID / @g:ID canvas entities
	if entityMentions := ExtractEntityMentions(in.UserText, in.Board); len(entityMentions) > 0 {
		user.WriteString("\nREFERENCED CANVAS ENTITIES (from Operator @mentions):\n")
		user.WriteString(FormatEntityMentionsContext(entityMentions))
		user.WriteString("\n")
	}

	// Recent Conversation History (last 12 messages)
	if len(in.Board.ChatMessages) > 0 {
		user.WriteString("\nRECENT CONVERSATION:\n")
		start := 0
		if len(in.Board.ChatMessages) > 12 {
			start = len(in.Board.ChatMessages) - 12
		}
		for _, m := range in.Board.ChatMessages[start:] {
			txt := m.Text
			if len(txt) > 500 {
				txt = txt[:500] + "…"
			}
			fmt.Fprintf(&user, "%s: %s\n", strings.ToUpper(m.Sender), txt)
		}
	}

	fmt.Fprintf(&user, "\nLATEST OPERATOR MESSAGE:\n%s\n", strings.TrimSpace(in.UserText))
	return sys.String(), user.String()
}

// ParseAIDecision extracts a structured AIDecision from raw model output.
// If the model returns plain prose instead of JSON, it safely defaults to a non-mutating "chat" reply.
func ParseAIDecision(raw string) AIDecision {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return AIDecision{
			Reply:     "I received an empty response from the AI backend. Please try again.",
			IntentTag: "Chat",
			Action:    "chat",
		}
	}

	candidate := extractJSONObject(trimmed)
	if candidate != "" {
		var d AIDecision
		if err := json.Unmarshal([]byte(candidate), &d); err == nil && strings.TrimSpace(d.Reply) != "" {
			d.Action = normalizeAIAction(d.Action)
			if d.IntentTag == "" {
				d.IntentTag = defaultIntentTag(d.Action)
			}
			return d
		}
	}

	return AIDecision{
		Reply:     trimmed,
		IntentTag: "Chat",
		Action:    "chat",
	}
}

func extractJSONObject(s string) string {
	// Strip markdown ```json ... ``` fence if present
	if idx := strings.Index(s, "```"); idx != -1 {
		rest := s[idx+3:]
		if nl := strings.IndexByte(rest, '\n'); nl != -1 {
			rest = rest[nl+1:]
		}
		if end := strings.Index(rest, "```"); end != -1 {
			s = strings.TrimSpace(rest[:end])
		}
	}
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start == -1 || end == -1 || end <= start {
		return ""
	}
	return s[start : end+1]
}

func normalizeAIAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "chat", "dispatch_goal", "dispatch_task", "steer_pods", "add_member",
		"switch_team", "pin_memory", "clear_memory", "close_goal", "disband_goal", "disband_task", "clear_canvas",
		"approve_all", "pause_pods", "resume_pods", "tidy_board", "create_frame", "create_sticky", "create_media", "create_image":
		return strings.ToLower(strings.TrimSpace(action))
	default:
		return "chat"
	}
}

func defaultIntentTag(action string) string {
	switch action {
	case "dispatch_goal":
		return "Goal"
	case "dispatch_task":
		return "Task"
	case "steer_pods":
		return "Steering"
	case "add_member", "switch_team":
		return "Team"
	case "pin_memory", "clear_memory":
		return "Memory"
	case "close_goal":
		return "Archive"
	case "disband_goal", "disband_task":
		return "Disband"
	case "approve_all":
		return "Approval"
	case "pause_pods", "resume_pods":
		return "Control"
	case "clear_canvas", "tidy_board", "create_frame", "create_sticky", "create_media", "create_image":
		return "Workspace"
	default:
		return "Chat"
	}
}

func formatSecs(sec int) string {
	if sec <= 0 {
		return "0s"
	}
	m := sec / 60
	s := sec % 60
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}
