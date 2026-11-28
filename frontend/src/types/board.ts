export type ToolMode = 'select' | 'hand' | 'sticky' | 'frame' | 'memory';

export type NodeType = 'frame' | 'goal' | 'agent' | 'diff' | 'memory' | 'sticky' | 'attachment' | 'media';

export type StickyColor = 'butter' | 'mint' | 'sky' | 'blush' | 'sand';

export type FrameTone = 'neutral' | 'blue' | 'amber' | 'emerald';

export type RuntimeEngine =
  | 'Claude Code'
  | 'Antigravity CLI'
  | 'Gemini CLI'
  | 'Codex CLI'
  | 'OpenCode'
  | 'QA Runner';

export type EffortLevel = 'low' | 'medium' | 'high' | 'max';

export type DomainTag =
  | 'Legal'
  | 'Film & Media'
  | 'Research'
  | 'Product'
  | 'Engineering'
  | 'Content & Marketing'
  | 'General';

export type DeviceOS = 'macOS' | 'Linux' | 'Windows';

export type DeviceStatus = 'online' | 'busy' | 'offline';

export interface DeviceDirectory {
  id: string;
  path: string;
  repoName: string; // Folder or project name
  branch: string;   // Workspace label, draft revision, or git branch
  stack: string;    // Contents / domain summary (e.g. "Legal Briefs · PDF", "Fountain Script · LUTs")
}

export interface ClientDevice {
  id: string;
  name: string;
  hostname: string;
  os: DeviceOS;
  status: DeviceStatus;
  location: string;
  installedClis: RuntimeEngine[];
  installedModels?: Record<string, string[]>;
  directories: DeviceDirectory[];
  lastSeen: string;
}

export interface MountedDirectory {
  deviceId: string;
  directoryId: string;
}

export type AgentPersona = string;

export type AutonomyLevel = 'ask_always' | 'ask_risky' | 'auto_safe';

export type AutonomyPolicy = 'strict_gates' | 'balanced' | 'autonomous_diff';

export type SkillCategory =
  | 'Legal'
  | 'Film & Media'
  | 'Research'
  | 'Writing'
  | 'Engineering'
  | 'Design'
  | 'Security'
  | 'Operations'
  | 'Content & Marketing';

export interface Skill {
  id: string;
  name: string;
  category: SkillCategory;
  description: string;
  triggers: string[];
  checklistSteps: string[];
  allowedTools: string[];
  enabled: boolean;
  isPreset?: boolean;
}

export interface PersonaProfile {
  id: string;
  name: string;
  domain: DomainTag;
  archetype: string;
  tone: string;
  instructions: string;
  recommendedSkillIds: string[];
  defaultEffort: EffortLevel;
  /** Optional CLI preselected for new members using this persona. */
  defaultCliRuntime?: RuntimeEngine;
  /** Model alias for defaultCliRuntime only. */
  defaultModel?: string;
  isPreset?: boolean;
}

export interface TeamMember {
  id: string;
  name: string;
  role: string;
  monogram: string;
  accentHex: string;
  avatarUrl?: string;
  personaId?: string;
  customInstructions?: string;
  skillIds: string[];
  cliRuntime: RuntimeEngine;
  model?: string;
  effortLevel: EffortLevel;
  autonomy: AutonomyLevel;
  preferredDeviceId?: string;
}

export interface AgentTeam {
  id: string;
  name: string;
  domain: DomainTag;
  mission: string;
  autonomyPolicy: AutonomyPolicy;
  collaborationMode: 'parallel' | 'sequential';
  members: TeamMember[];
  guardrails: string[];
  /** Workspaces this team may be used in. Empty means all workspaces. */
  allowedWorkspaceIds: string[];
}

export type TeamInput = Omit<AgentTeam, 'id'> & { id?: string };

export type AgentStatus =
  | 'queued'
  | 'running'
  | 'needs_you'
  | 'waiting_human'
  | 'approved'
  | 'revising'
  | 'done'
  | 'paused'
  | 'error'
  | 'stuck';

export type GoalStatus = 'draft' | 'decomposing' | 'orchestrating' | 'complete';

export type DiffReviewStatus = 'pending' | 'approved' | 'changes_requested';

export interface BaseNode {
  id: string;
  shortId?: string;
  type: NodeType;
  x: number;
  y: number;
  width: number;
  height: number;
  zIndex: number;
}

export interface FrameNode extends BaseNode {
  type: 'frame';
  title: string;
  phaseLabel: string;
  tone: FrameTone;
  createdBy?: 'orchestrator' | 'operator';
}

export interface GoalNode extends BaseNode {
  type: 'goal';
  title: string;
  prompt: string;
  status: GoalStatus;
  estimatedSeconds?: number;
  spawnedTaskIds: string[];
  targetBranch: string;
}

export interface AgentStep {
  id: string;
  label: string;
  done: boolean;
}

export interface TerminalLine {
  id: string;
  time: string;
  kind: 'cmd' | 'info' | 'patch' | 'warn' | 'ok';
  text: string;
}

export interface AgentNode extends BaseNode {
  type: 'agent';
  memberId?: string;
  personaId?: string;
  personaName?: string;
  persona: AgentPersona; // Displayed member name
  roleLabel?: string;
  monogram?: string;
  accentHex?: string;
  avatarUrl?: string;
  cliRuntime?: RuntimeEngine;
  model?: string;
  effortLevel?: EffortLevel;
  deviceId?: string;
  deviceName?: string;
  workingDir?: string;
  equippedSkillIds?: string[];
  title: string;
  summary: string;
  status: AgentStatus;
  elapsedSeconds: number;
  estimatedSeconds?: number;
  steps: AgentStep[];
  logs: string[];
  terminalLines?: TerminalLine[];
  filesTouched: number;
  pendingGateId?: string;
  waitingOn?: string;
  errorMessage?: string;
  lastActivityAt?: string;
  sessionId?: string;
  resultSummary?: string;
  usage?: PodUsage;
  ownedPaths?: string[];
  modifiedFiles?: string[];
}

/** Token use and cost (at API rates) the pod's CLI runs reported, totalled over every run. */
export interface PodUsage {
  runs?: number;
  turns?: number;
  costUsd?: number;
  inputTokens?: number;
  outputTokens?: number;
  cacheReadTokens?: number;
  cacheWriteTokens?: number;
}

export interface DiffLine {
  id: string;
  type: 'context' | 'add' | 'remove';
  lineNumber: number;
  content: string;
}

export interface DiffComment {
  id: string;
  lineNumber?: number;
  author: string;
  text: string;
  createdAt: string;
  resolved: boolean;
}

export interface DiffNode extends BaseNode {
  type: 'diff';
  filePath: string;
  language: string;
  summary: string;
  authorAgent: AgentPersona;
  deviceName?: string;
  workingDir?: string;
  sourceAgentId?: string;
  reviewStatus: DiffReviewStatus;
  lines: DiffLine[];
  comments: DiffComment[];
}

export interface MemoryEntry {
  id: string;
  shortId?: string;
  text: string;
  source: string;
  category: 'Decision' | 'Constraint' | 'Convention';
  updatedAt: string;
}

export interface MemoryNode extends BaseNode {
  type: 'memory';
  title: string;
  entries: MemoryEntry[];
}

export interface StickyNode extends BaseNode {
  type: 'sticky';
  text: string;
  color: StickyColor;
  author: string;
}

export interface Attachment {
  id: string;
  shortId?: string;
  workspaceId: string;
  goalId?: string;
  podId?: string;
  messageId?: string;
  source: 'orchestrator_chat' | 'agent_chat' | 'canvas' | string;
  fileName: string;
  mimeType: string;
  sizeBytes: number;
  storagePath?: string;
  downloadUrl: string;
  extractedText?: string;
  textTruncated?: boolean;
  uploadedBy?: string;
  createdAt: string;
}

export interface AttachmentNode extends BaseNode {
  type: 'attachment';
  title: string;
  attachmentId?: string;
  filePath?: string;
  summary?: string;
  text?: string;
  mimeType?: string;
  sizeBytes?: number;
  downloadUrl?: string;
  goalId?: string;
  podId?: string;
  author?: string;
}

export type MediaKind = 'image' | 'svg' | 'video' | 'audio' | 'pdf' | 'text' | 'file';

/** Reference to a file in a device's shared folder; the hub streams it on demand. */
export interface MediaNode extends BaseNode {
  type: 'media';
  /** Set by the hub. Absent only on an optimistic node the hub hasn't confirmed yet. */
  mediaKind?: MediaKind;
  deviceId: string;
  filePath: string;
  /** Optional caption; the UI falls back to the file's base name. */
  title?: string;
  createdBy?: 'operator' | 'orchestrator';
}

export type CanvasNode =
  | FrameNode
  | GoalNode
  | AgentNode
  | DiffNode
  | MemoryNode
  | StickyNode
  | AttachmentNode
  | MediaNode;

export type EdgeKind = 'dependency' | 'produces' | 'context';

export interface CanvasEdge {
  id: string;
  sourceId: string;
  targetId: string;
  kind: EdgeKind;
  label?: string;
}

export type InboxItemKind = 'permission' | 'question' | 'diff_review';

export interface InboxItem {
  id: string;
  nodeId: string;
  agentName: AgentPersona;
  kind: InboxItemKind;
  title: string;
  detail: string;
  commandPreview?: string;
  options?: string[];
  status: 'open' | 'resolved';
  resolution?: string;
  createdAt: string;
}

export interface ActivityItem {
  id: string;
  actor: string;
  action: string;
  detail: string;
  nodeId?: string;
  timestamp: string;
  kind: 'handoff' | 'gate' | 'memory' | 'diff' | 'system' | 'steer';
}

export interface ChatActionRef {
  label: string;
  nodeId?: string;
}

export type ChatMessageCategory = 'goal' | 'inquiry' | 'workspace' | 'standalone';

export interface ChatMessage {
  id: string;
  sender: 'operator' | 'orchestrator';
  text: string;
  timestamp: string;
  category?: ChatMessageCategory;
  goalId?: string;
  goalTitle?: string;
  parentMessageId?: string;
  intentTag?:
    | 'Chat'
    | 'Plan'
    | 'Goal'
    | 'Task'
    | 'Steering'
    | 'Standup'
    | 'Control'
    | 'Team'
    | 'Device'
    | 'Workspace'
    | 'Memory'
    | 'Approval'
    | 'Inquiry'
    | 'Archive'
    | 'Disband'
    | 'Error';
  actions?: ChatActionRef[];
  thinkingSteps?: string[];
  attachmentIds?: string[];
}

export interface ArchivedGoal {
  id: string;
  goal: GoalNode;
  closedAt: string;
  teamName: string;
  summaryNote: string;
  tasks: AgentNode[];
  outputs: DiffNode[];
  attachments?: Attachment[];
  edges: CanvasEdge[];
  frame?: FrameNode;
  frames?: FrameNode[];
  activities: ActivityItem[];
  messages: ChatMessage[];
}

export interface ViewportState {
  x: number;
  y: number;
  zoom: number;
}

export interface Board {
  id: string;
  name: string;
  subtitle: string;
  logo?: string;
  archived?: boolean;
  activeTeamId: string;
  mountedDirectories: MountedDirectory[];
  viewport: ViewportState;
  nodes: CanvasNode[];
  edges: CanvasEdge[];
  inboxItems: InboxItem[];
  activities: ActivityItem[];
  chatMessages: ChatMessage[];
  attachments?: Attachment[];
  archivedGoals?: ArchivedGoal[];
  orchestratorThinking?: boolean;
  orchestratorThinkingSteps?: string[];
  simulationRunning: boolean;
  updatedAt: string;
}

export interface ToastMessage {
  id: string;
  title: string;
  detail?: string;
  tone?: 'default' | 'success' | 'warning';
}
