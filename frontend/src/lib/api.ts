import {
  AgentTeam,
  Attachment,
  Board,
  CanvasNode,
  ClientDevice,
  DeviceDirectory,
  MemoryEntry,
  PersonaProfile,
  Skill,
  TeamInput,
  ViewportState,
} from '../types/board';

export interface AuthUser {
  id: string;
  email: string;
  displayName: string;
  totpEnabled: boolean;
}

export interface AuthStatus {
  initialized?: boolean;
  instanceTitle?: string;
  publicUrl?: string;
  simMode?: boolean;
  authRequired: boolean;
  authenticated: boolean;
  totpRequired: boolean;
  smtpEnabled: boolean;
  user?: AuthUser;
}

export type EmailProvider = 'none' | 'smtp' | 'ses' | 'resend' | 'postmark';
export type OrchestratorProvider = 'auto' | 'device_cli' | 'anthropic' | 'openai' | 'gemini';

export interface OrchestratorConfigInput {
  provider: OrchestratorProvider;
  model?: string;
  apiKey?: string;
  clearApiKey?: boolean;
  baseUrl?: string;
  cliRuntime?: string;
  effortLevel?: string;
  customSystemPrompt?: string;
}

export interface EmailConfigInput {
  provider: EmailProvider;
  fromEmail: string;
  fromName: string;
  smtpHost?: string;
  smtpPort?: string;
  smtpUser?: string;
  smtpPass?: string;
  sesRegion?: string;
  sesAccessKey?: string;
  sesSecretKey?: string;
  apiKey?: string;
}

export interface DiscordConfigInput {
  enabled: boolean;
  webhookUrl?: string;
  channelLabel?: string;
  notifyGoals: boolean;
  notifyGates: boolean;
  notifySteer: boolean;
  notifyDisband: boolean;
  notifyDevice: boolean;
}

export interface HubSettingsMasked {
  initialized: boolean;
  instanceTitle: string;
  publicUrl: string;
  adminEmail: string;
  email: {
    provider: EmailProvider;
    fromEmail: string;
    fromName: string;
    smtpHost?: string;
    smtpPort?: string;
    smtpUser?: string;
    hasSmtpPass?: boolean;
    sesRegion?: string;
    sesAccessKey?: string;
    hasSesSecretKey?: boolean;
    hasApiKey?: boolean;
  };
  discord: {
    enabled: boolean;
    hasWebhookUrl?: boolean;
    channelLabel?: string;
    notifyGoals: boolean;
    notifyGates: boolean;
    notifySteer: boolean;
    notifyDisband: boolean;
    notifyDevice: boolean;
  };
  orchestrator?: {
    provider: OrchestratorProvider;
    model?: string;
    hasApiKey?: boolean;
    baseUrl?: string;
    cliRuntime?: string;
    effortLevel?: string;
    customSystemPrompt?: string;
  };
}

export interface SetupPayload {
  instanceTitle: string;
  publicUrl: string;
  adminEmail: string;
  adminName?: string;
  email: EmailConfigInput;
  discord: DiscordConfigInput;
  orchestrator?: OrchestratorConfigInput;
}

export interface WorkspaceSnapshot {
  boards: Board[];
  teams: AgentTeam[];
  personas: PersonaProfile[];
  skills: Skill[];
  devices: ClientDevice[];
}

export interface BrowserWSEvent {
  type: string;
  workspaceId: string;
  timestamp: string;
  payload: unknown;
}

export interface DeviceFileEntry {
  path: string;
  relPath: string;
  name: string;
  isDir: boolean;
  root: string;
}

export interface DeviceFilesResponse {
  deviceId: string;
  deviceName: string;
  online: boolean;
  fallback?: boolean;
  entries: DeviceFileEntry[];
  error?: string;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data as T;
}

function browserAction(id: string, agentId: string, action: 'takeover' | 'handback' | 'decline', body: object = {}) {
  return request<{ board: Board }>(
    `/api/workspaces/${encodeURIComponent(id)}/tasks/${encodeURIComponent(agentId)}/browser/${action}`,
    { method: 'POST', body: JSON.stringify(body) }
  );
}

export const hubApi = {
  // Initial Hub Setup & Settings
  setupStatus: () =>
    request<{ initialized: boolean; instanceTitle: string; publicUrl: string }>('/api/setup/status'),
  completeSetup: (payload: SetupPayload) =>
    request<{ initialized: boolean; settings: HubSettingsMasked; user: AuthUser }>(
      '/api/setup/complete',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  getSettings: () => request<HubSettingsMasked>('/api/settings'),
  updateSettings: (payload: SetupPayload) =>
    request<HubSettingsMasked>('/api/settings', { method: 'PUT', body: JSON.stringify(payload) }),
  testEmail: (
    payload: { to: string; instanceTitle: string; email: EmailConfigInput },
    duringSetup = false
  ) =>
    request<{ ok: boolean; provider: string }>(
      duringSetup ? '/api/setup/test-email' : '/api/settings/test-email',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  testDiscord: (
    payload: { instanceTitle: string; discord: DiscordConfigInput },
    duringSetup = false
  ) =>
    request<{ ok: boolean }>(
      duringSetup ? '/api/setup/test-discord' : '/api/settings/test-discord',
      { method: 'POST', body: JSON.stringify(payload) }
    ),
  testOrchestrator: (payload: { orchestrator: OrchestratorConfigInput }) =>
    request<{ ok: boolean; backend: string; reply: string }>('/api/settings/test-orchestrator', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  // Auth (Magic Link + Optional TOTP)
  authMe: () => request<AuthStatus>('/api/auth/me'),
  requestMagicLink: (email: string, displayName?: string) =>
    request<{ sent: boolean; email: string; devMagicLink?: string; devToken?: string }>(
      '/api/auth/magic-link',
      { method: 'POST', body: JSON.stringify({ email, displayName }) }
    ),
  verifyMagicLink: (token: string) =>
    request<{ status: string; authenticated: boolean; totpRequired: boolean; user: AuthUser }>(
      '/api/auth/verify',
      { method: 'POST', body: JSON.stringify({ token }) }
    ),
  verifyTotp: (code: string) =>
    request<{ status: string; authenticated: boolean; totpRequired: boolean; user: AuthUser }>(
      '/api/auth/totp/verify',
      { method: 'POST', body: JSON.stringify({ code }) }
    ),
  setupTotp: () =>
    request<{ secret: string; otpauthUri: string }>('/api/auth/totp/setup', { method: 'POST' }),
  confirmTotp: (code: string) =>
    request<{ totpEnabled: boolean; user: AuthUser }>('/api/auth/totp/confirm', {
      method: 'POST',
      body: JSON.stringify({ code }),
    }),
  disableTotp: (code: string) =>
    request<{ totpEnabled: boolean; user: AuthUser }>('/api/auth/totp/disable', {
      method: 'POST',
      body: JSON.stringify({ code }),
    }),
  logout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),

  // Full state & workspaces
  getState: (workspaceId?: string) =>
    request<WorkspaceSnapshot>(
      workspaceId
        ? `/api/state?workspaceId=${encodeURIComponent(workspaceId)}`
        : '/api/state'
    ),
  resetPresets: (workspaceId?: string) =>
    request<WorkspaceSnapshot>(
      workspaceId
        ? `/api/workspaces/${encodeURIComponent(workspaceId)}/reset-presets`
        : '/api/reset-presets',
      { method: 'POST' }
    ),
  createWorkspace: (name: string, starterTeamId?: string) =>
    request<Board>('/api/workspaces', {
      method: 'POST',
      body: JSON.stringify({ name, starterTeamId }),
    }),
  patchWorkspace: (
    id: string,
    patch: {
      name?: string;
      subtitle?: string;
      logo?: string;
      archived?: boolean;
      viewport?: ViewportState;
      simulationRunning?: boolean;
      board?: Board;
    }
  ) =>
    request<{ board: Board; snapshot?: WorkspaceSnapshot }>(`/api/workspaces/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    }),
  deleteWorkspace: (id: string) =>
    request<{ deleted: string }>(`/api/workspaces/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  batchNodes: (id: string, nodes: CanvasNode[]) =>
    request<Board>(`/api/workspaces/${id}/nodes/batch`, {
      method: 'PATCH',
      body: JSON.stringify({ nodes }),
    }),
  createOperatorNode: (id: string, type: 'sticky' | 'frame' | 'memory', x: number, y: number) =>
    request<{ node: CanvasNode; board: Board }>(`/api/workspaces/${id}/operator-nodes`, {
      method: 'POST',
      body: JSON.stringify({ type, x, y }),
    }),
  deleteNodes: (id: string, ids: string[]) =>
    request<Board>(`/api/workspaces/${id}/nodes`, {
      method: 'DELETE',
      body: JSON.stringify({ ids }),
    }),
  addMemory: (id: string, memoryNodeId: string | null, text: string, category: MemoryEntry['category']) =>
    request<Board>(`/api/workspaces/${id}/memory`, {
      method: 'POST',
      body: JSON.stringify({ memoryNodeId: memoryNodeId ?? '', text, category }),
    }),
  deleteMemory: (id: string, nodeId: string, entryId: string) =>
    request<Board>(`/api/workspaces/${id}/memory/${nodeId}/entries/${entryId}`, {
      method: 'DELETE',
    }),
  tidyWorkspace: (id: string) =>
    request<Board>(`/api/workspaces/${id}/tidy`, { method: 'POST' }),
  importWorkspace: (bundle: unknown) =>
    request<{ board: Board; snapshot: WorkspaceSnapshot }>('/api/workspaces/import', {
      method: 'POST',
      body: JSON.stringify(bundle),
    }),

  // Orchestrator & Goal Lifecycle
  uploadAttachment: async (
    id: string,
    file: File,
    meta: { goalId?: string; podId?: string; source?: string } = {}
  ): Promise<Attachment> => {
    const form = new FormData();
    form.append('file', file, file.name);
    if (meta.goalId) form.append('goalId', meta.goalId);
    if (meta.podId) form.append('podId', meta.podId);
    if (meta.source) form.append('source', meta.source);
    // No Content-Type header: the browser sets the multipart boundary.
    const res = await fetch(`/api/workspaces/${encodeURIComponent(id)}/attachments`, {
      method: 'POST',
      credentials: 'include',
      body: form,
    });
    const text = await res.text();
    const data = text ? JSON.parse(text) : {};
    if (!res.ok) throw new Error(data.error || `Upload failed (${res.status})`);
    return data.attachment as Attachment;
  },
  sendAgentMessage: (id: string, agentId: string, text: string, attachmentIds: string[]) =>
    request<{ board: Board }>(
      `/api/workspaces/${encodeURIComponent(id)}/tasks/${encodeURIComponent(agentId)}/messages`,
      { method: 'POST', body: JSON.stringify({ text, attachmentIds }) }
    ),
  sendOrchestratorMessage: (
    id: string,
    text: string,
    options?: { replyToMessageId?: string; goalId?: string; attachmentIds?: string[] }
  ) =>
    request<{
      board: Board;
      teams: AgentTeam[];
      focusNodeId?: string;
      aiBackend?: string;
      toast?: { title?: string; detail?: string; tone?: 'default' | 'success' | 'warning' };
    }>(`/api/workspaces/${id}/orchestrator/messages`, {
      method: 'POST',
      body: JSON.stringify({
        text,
        reply_to_message_id: options?.replyToMessageId,
        goal_id: options?.goalId,
        attachmentIds: options?.attachmentIds,
      }),
    }),
  closeGoal: (id: string, goalId: string) =>
    request<{ board: Board; archived?: { goal: { title: string } } }>(
      `/api/workspaces/${id}/goals/${goalId}/close`,
      { method: 'POST' }
    ),
  reopenArchive: (id: string, archiveId: string) =>
    request<Board>(`/api/workspaces/${id}/archives/${archiveId}/reopen`, { method: 'POST' }),

  // Browser handoff: the Operator takes over a pod's browser, hands it back (optional note), or declines.
  browserTakeover: (id: string, agentId: string) => browserAction(id, agentId, 'takeover'),
  browserHandBack: (id: string, agentId: string, note?: string) =>
    browserAction(id, agentId, 'handback', { note }),
  browserDecline: (id: string, agentId: string, note?: string) =>
    browserAction(id, agentId, 'decline', { note }),

  // Inbox & Diffs
  resolveInbox: (
    id: string,
    itemId: string,
    action: 'approve' | 'deny' | 'answer',
    resolution: string,
    pinToMemory: boolean
  ) =>
    request<Board>(`/api/workspaces/${id}/inbox/${itemId}/resolve`, {
      method: 'POST',
      body: JSON.stringify({ action, resolution, pin_to_memory: pinToMemory }),
    }),
  approveDiff: (id: string, diffId: string) =>
    request<Board>(`/api/workspaces/${id}/diffs/${diffId}/approve`, { method: 'POST' }),
  requestDiffChanges: (id: string, diffId: string, note?: string) =>
    request<Board>(`/api/workspaces/${id}/diffs/${diffId}/request-changes`, {
      method: 'POST',
      body: JSON.stringify({ note }),
    }),
  addDiffComment: (id: string, diffId: string, text: string, lineNumber?: number) =>
    request<Board>(`/api/workspaces/${id}/diffs/${diffId}/comments`, {
      method: 'POST',
      body: JSON.stringify({ text, line_number: lineNumber }),
    }),
  toggleDiffComment: (id: string, diffId: string, commentId: string) =>
    request<Board>(`/api/workspaces/${id}/diffs/${diffId}/comments/${commentId}/toggle`, {
      method: 'POST',
    }),

  // Teams, Library, Devices
  listWorkspaceTeams: (workspaceId: string) =>
    request<AgentTeam[]>(`/api/workspaces/${encodeURIComponent(workspaceId)}/teams`),
  saveTeam: (workspaceId: string, team: TeamInput) =>
    request<AgentTeam>(
      team.id
        ? `/api/workspaces/${encodeURIComponent(workspaceId)}/teams/${encodeURIComponent(team.id)}`
        : `/api/workspaces/${encodeURIComponent(workspaceId)}/teams`,
      {
        method: team.id ? 'PUT' : 'POST',
        body: JSON.stringify(team),
      }
    ),
  deleteTeam: (workspaceId: string, teamId: string) =>
    request<{ deleted: string }>(
      `/api/workspaces/${encodeURIComponent(workspaceId)}/teams/${encodeURIComponent(teamId)}`,
      { method: 'DELETE' }
    ),
  setActiveTeam: (workspaceId: string, teamId: string) =>
    request<Board>(`/api/workspaces/${workspaceId}/active-team`, {
      method: 'POST',
      body: JSON.stringify({ teamId }),
    }),

  savePersona: (persona: Omit<PersonaProfile, 'id'> & { id?: string }) =>
    request<PersonaProfile>(
      persona.id ? `/api/library/personas/${persona.id}` : '/api/library/personas',
      { method: persona.id ? 'PUT' : 'POST', body: JSON.stringify(persona) }
    ),
  deletePersona: (id: string) =>
    request<{ deleted: string }>(`/api/library/personas/${id}`, { method: 'DELETE' }),

  saveSkill: (skill: Omit<Skill, 'id'> & { id?: string }) =>
    request<Skill>(skill.id ? `/api/library/skills/${skill.id}` : '/api/library/skills', {
      method: skill.id ? 'PUT' : 'POST',
      body: JSON.stringify(skill),
    }),
  deleteSkill: (id: string) =>
    request<{ deleted: string }>(`/api/library/skills/${id}`, { method: 'DELETE' }),

  createPairToken: () =>
    request<{ code: string; expiresAt: string; command: string }>('/api/devices/pair-token', {
      method: 'POST',
    }),
  createManualDevice: (device: Omit<ClientDevice, 'id' | 'lastSeen'>) =>
    request<ClientDevice>('/api/devices', { method: 'POST', body: JSON.stringify(device) }),
  toggleDeviceStatus: (deviceId: string) =>
    request<ClientDevice[]>(`/api/devices/${deviceId}/status`, { method: 'POST' }),
  addDeviceDirectory: (deviceId: string, dir: Omit<DeviceDirectory, 'id'>) =>
    request<DeviceDirectory>(`/api/devices/${deviceId}/directories`, {
      method: 'POST',
      body: JSON.stringify(dir),
    }),
  listDeviceFiles: (deviceId: string, q = '', limit = 30) => {
    const params = new URLSearchParams();
    if (q) params.set('q', q);
    if (limit) params.set('limit', String(limit));
    const qs = params.toString();
    return request<DeviceFilesResponse>(
      `/api/devices/${encodeURIComponent(deviceId)}/files${qs ? `?${qs}` : ''}`
    );
  },
  deleteDevice: (deviceId: string) =>
    request<{ deleted: string }>(`/api/devices/${deviceId}`, { method: 'DELETE' }),
  toggleMount: (workspaceId: string, deviceId: string, directoryId: string) =>
    request<Board>(`/api/workspaces/${workspaceId}/mounts/toggle`, {
      method: 'POST',
      body: JSON.stringify({ deviceId, directoryId }),
    }),
};

export function getMemberAvatarUrl(seed: string, avatarUrl?: string): string {
  if (avatarUrl) return avatarUrl;
  const clean = encodeURIComponent((seed || 'teef-member').trim() || 'teef-member');
  return `/api/avatars/rings?seed=${clean}`;
}

export function connectWorkspaceWS(
  workspaceId: string,
  onEvent: (ev: BrowserWSEvent) => void
): () => void {
  let closed = false;
  let ws: WebSocket | null = null;
  let timer: number | undefined;

  const connect = () => {
    if (closed) return;
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = `${proto}//${window.location.host}/ws/workspaces/${encodeURIComponent(workspaceId)}`;
    const socket = new WebSocket(url);
    ws = socket;

    socket.onmessage = (evt) => {
      if (closed || ws !== socket) return;
      try {
        const parsed = JSON.parse(String(evt.data)) as BrowserWSEvent;
        if (parsed.workspaceId && parsed.workspaceId !== workspaceId) return;
        onEvent(parsed);
      } catch {
        // ignore malformed frames
      }
    };
    socket.onclose = () => {
      if (closed || ws !== socket) return;
      timer = window.setTimeout(connect, 2500);
    };
    socket.onerror = () => {
      if (closed || ws !== socket) return;
      socket.close();
    };
  };

  connect();
  return () => {
    closed = true;
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timer = undefined;
    }
    if (ws) {
      const stale = ws;
      ws = null;
      stale.onmessage = null;
      stale.onclose = null;
      stale.onerror = null;
      stale.close();
    }
  };
}
