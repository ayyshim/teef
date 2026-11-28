import {
  ActivityItem,
  AgentNode,
  AgentTeam,
  ArchivedGoal,
  Board,
  CanvasEdge,
  CanvasNode,
  ChatActionRef,
  ChatMessage,
  ClientDevice,
  DiffNode,
  EffortLevel,
  FrameNode,
  GoalNode,
  MemoryEntry,
  MemoryNode,
  PersonaProfile,
  RuntimeEngine,
  Skill,
  StickyNode,
  TeamMember,
  TerminalLine,
} from '../types/board';
import { personaRuntimeDefaults } from '../lib/personaDefaults';

function uid(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}-${Date.now().toString(36).slice(-4)}`;
}

export function nowLabel(): string {
  return 'Just now';
}

function clockTime(): string {
  const d = new Date();
  return [d.getHours(), d.getMinutes(), d.getSeconds()]
    .map((n) => String(n).padStart(2, '0'))
    .join(':');
}

export function isNodeInsideFrame(node: CanvasNode, frame: FrameNode): boolean {
  if (node.id === frame.id || node.type === 'frame') return false;
  const cx = node.x + node.width / 2;
  const cy = node.y + node.height / 2;
  return (
    cx >= frame.x &&
    cx <= frame.x + frame.width &&
    cy >= frame.y &&
    cy <= frame.y + frame.height
  );
}

function cliCommandPrefix(cli: RuntimeEngine): string {
  switch (cli) {
    case 'Claude Code':
      return 'claude';
    case 'Antigravity CLI':
      return 'antigravity run';
    case 'Gemini CLI':
      return 'gemini';
    case 'Codex CLI':
      return 'codex';
    case 'OpenCode':
      return 'opencode';
    case 'QA Runner':
    default:
      return 'teef-runner';
  }
}

function matchSkillsForText(text: string, skills: Skill[], fallbackIds: string[]): Skill[] {
  const lower = text.toLowerCase();
  const enabled = skills.filter((s) => s.enabled);
  const matched = enabled.filter((skill) =>
    skill.triggers.some((t) => lower.includes(t.toLowerCase()))
  );
  if (matched.length > 0) return matched.slice(0, 2);
  const byFallback = enabled.filter((s) => fallbackIds.includes(s.id));
  return byFallback.length > 0 ? byFallback.slice(0, 2) : enabled.slice(0, 1);
}

function pickMemberForIntent(
  text: string,
  members: TeamMember[],
  skills: Skill[]
): TeamMember | undefined {
  if (members.length === 0) return undefined;
  const lower = text.toLowerCase();

  // Direct member name match wins
  const direct = members.find((m) => lower.includes(m.name.toLowerCase()));
  if (direct) return direct;

  let best = members[0];
  let bestScore = -1;
  for (const member of members) {
    let score = 0;
    const roleWords = member.role.toLowerCase().split(/\s+/);
    for (const rw of roleWords) {
      if (rw.length > 2 && lower.includes(rw)) score += 3;
    }
    for (const sid of member.skillIds) {
      const sk = skills.find((s) => s.id === sid && s.enabled);
      if (!sk) continue;
      for (const trigger of sk.triggers) {
        if (lower.includes(trigger.toLowerCase())) score += 2;
      }
    }
    if (score > bestScore) {
      bestScore = score;
      best = member;
    }
  }
  return best;
}

interface ResolvedDeviceTarget {
  deviceId?: string;
  deviceName: string;
  workingDir: string;
  cliRuntime: RuntimeEngine;
}

function resolveDeviceTarget(
  board: Board,
  member: TeamMember | undefined,
  devices: ClientDevice[],
  hintText = ''
): ResolvedDeviceTarget {
  const lowerHint = hintText.toLowerCase();
  const mounted = (board.mountedDirectories ?? [])
    .map((m) => {
      const dev = devices.find((d) => d.id === m.deviceId);
      const dir = dev?.directories.find((d) => d.id === m.directoryId);
      return dev && dir ? { dev, dir } : null;
    })
    .filter(
      (x): x is { dev: ClientDevice; dir: ClientDevice['directories'][number] } => Boolean(x)
    );

  const onlineMounted = mounted.filter((m) => m.dev.status !== 'offline');
  const pool = onlineMounted.length > 0 ? onlineMounted : mounted;
  const desiredCli: RuntimeEngine = member?.cliRuntime ?? 'Claude Code';

  // 1. Explicit mention of device or folder in prompt
  const explicit = pool.find(
    (m) =>
      lowerHint.includes(m.dev.name.toLowerCase()) ||
      lowerHint.includes(m.dir.repoName.toLowerCase()) ||
      (lowerHint.includes('macbook') && m.dev.name.toLowerCase().includes('macbook')) ||
      (lowerHint.includes('workstation') && m.dev.name.toLowerCase().includes('workstation')) ||
      (lowerHint.includes('mini') && m.dev.name.toLowerCase().includes('mini'))
  );
  if (explicit) {
    return {
      deviceId: explicit.dev.id,
      deviceName: explicit.dev.name,
      workingDir: explicit.dir.path,
      cliRuntime: desiredCli,
    };
  }

  // 2. Member's preferred device if mounted & online
  if (member?.preferredDeviceId) {
    const pref = pool.find((m) => m.dev.id === member.preferredDeviceId);
    if (pref) {
      return {
        deviceId: pref.dev.id,
        deviceName: pref.dev.name,
        workingDir: pref.dir.path,
        cliRuntime: desiredCli,
      };
    }
  }

  // 3. Online mounted device that has the member's CLI installed
  const matchingCli = pool.find((m) => m.dev.installedClis.includes(desiredCli));
  if (matchingCli) {
    return {
      deviceId: matchingCli.dev.id,
      deviceName: matchingCli.dev.name,
      workingDir: matchingCli.dir.path,
      cliRuntime: desiredCli,
    };
  }

  // 4. First mounted directory or first online device
  if (pool[0]) {
    return {
      deviceId: pool[0].dev.id,
      deviceName: pool[0].dev.name,
      workingDir: pool[0].dir.path,
      cliRuntime: desiredCli,
    };
  }

  const fallbackDev = devices.find((d) => d.status !== 'offline') ?? devices[0];
  return {
    deviceId: fallbackDev?.id,
    deviceName: fallbackDev?.name ?? 'Local Hub Runner',
    workingDir: fallbackDev?.directories[0]?.path ?? '~/workspace',
    cliRuntime: desiredCli,
  };
}

function buildDomainArtifact(
  domain: AgentTeam['domain'] | undefined,
  slug: string,
  title: string
): { filePath: string; language: string; lines: DiffNode['lines'] } {
  if (domain === 'Legal') {
    return {
      filePath: `briefs/${slug}.md`,
      language: 'markdown',
      lines: [
        { id: uid('dl'), type: 'context', lineNumber: 12, content: `## Argument: ${title}` },
        { id: uid('dl'), type: 'add', lineNumber: 13, content: 'The record establishes that the challenged action exceeds statutory bounds.' },
        { id: uid('dl'), type: 'add', lineNumber: 14, content: 'Binding precedent requires heightened scrutiny under the controlling test.' },
        { id: uid('dl'), type: 'context', lineNumber: 15, content: 'Accordingly, the lower ruling should be affirmed on independent grounds.' },
      ],
    };
  }
  if (domain === 'Film & Media') {
    return {
      filePath: `production/${slug}.fountain`,
      language: 'fountain',
      lines: [
        { id: uid('dl'), type: 'context', lineNumber: 18, content: `INT./EXT. ${slug.toUpperCase().replace(/-/g, ' ')} - NIGHT` },
        { id: uid('dl'), type: 'add', lineNumber: 19, content: 'CAMERA pushes slowly on 35mm anamorphic as practical light sweeps the frame.' },
        { id: uid('dl'), type: 'add', lineNumber: 20, content: 'Beat. No dialogue—only rain against glass and distant street hum.' },
        { id: uid('dl'), type: 'context', lineNumber: 21, content: 'CUT TO BLACK.' },
      ],
    };
  }
  if (domain === 'Research' || domain === 'Product' || domain === 'General') {
    return {
      filePath: `drafts/${slug}-synthesis.md`,
      language: 'markdown',
      lines: [
        { id: uid('dl'), type: 'context', lineNumber: 8, content: `# Synthesis: ${title}` },
        { id: uid('dl'), type: 'add', lineNumber: 9, content: '- Primary findings cross-checked across mounted source folders.' },
        { id: uid('dl'), type: 'add', lineNumber: 10, content: '- Open assumptions flagged for Operator sign-off before publication.' },
        { id: uid('dl'), type: 'context', lineNumber: 11, content: '## Next Milestones' },
      ],
    };
  }
  return {
    filePath: `src/features/${slug}/handler.ts`,
    language: 'typescript',
    lines: [
      { id: uid('dl'), type: 'context', lineNumber: 12, content: `export async function execute${slug.replace(/[^a-zA-Z0-9]/g, '').slice(0, 14) || 'Task'}(ctx: RequestContext) {` },
      { id: uid('dl'), type: 'add', lineNumber: 13, content: '  const payload = validateInputSchema(ctx.body);' },
      { id: uid('dl'), type: 'add', lineNumber: 14, content: '  const result = await repository.commitAtomic(payload);' },
      { id: uid('dl'), type: 'add', lineNumber: 15, content: '  await auditLog.record({ actor: ctx.userId, ref: result.id });' },
      { id: uid('dl'), type: 'context', lineNumber: 16, content: '  return { status: "ok", id: result.id };' },
      { id: uid('dl'), type: 'context', lineNumber: 17, content: '}' },
    ],
  };
}

/**
 * TeamMember-, Persona-, Skill-, Effort-, and Multi-Device-aware goal decomposer.
 */
export function decomposeGoalOnBoard(
  board: Board,
  goalId: string,
  customPrompt?: string,
  customTitle?: string,
  teams: AgentTeam[] = [],
  personas: PersonaProfile[] = [],
  skills: Skill[] = [],
  devices: ClientDevice[] = []
): { board: Board; spawnedIds: string[]; diffId: string; frameId: string } {
  const goalNode = board.nodes.find(
    (n): n is GoalNode => n.id === goalId && n.type === 'goal'
  );
  if (!goalNode) {
    return { board, spawnedIds: [], diffId: '', frameId: '' };
  }

  const activeTeam = teams.find((t) => t.id === board.activeTeamId) ?? teams[0];
  const members = activeTeam?.members ?? [];

  const effectivePrompt =
    (customPrompt ?? goalNode.prompt).trim() ||
    'Coordinate the team to deliver the requested outcome end-to-end.';
  const effectiveTitle =
    (customTitle ?? goalNode.title).trim() ||
    effectivePrompt.slice(0, 52) + (effectivePrompt.length > 52 ? '…' : '');

  const slug =
    effectiveTitle
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-|-$/g, '')
      .slice(0, 26) || 'workspace-goal';

  const m1 = members[0];
  const m2 = members[1] ?? members[0];
  const m3 = members[2] ?? members[members.length - 1] ?? members[0];

  const getPersonaName = (m?: TeamMember) =>
    personas.find((p) => p.id === m?.personaId)?.name;

  const matchedSkills1 = matchSkillsForText(
    `${effectiveTitle} ${effectivePrompt}`,
    skills,
    m1?.skillIds ?? []
  );
  const primarySkill = matchedSkills1[0];
  const secondarySkill =
    skills.find((s) => m2?.skillIds.includes(s.id) && s.enabled) ?? primarySkill;

  const baseX = goalNode.x + goalNode.width + 90;
  const baseY = Math.max(60, goalNode.y - 68);

  const frameId = uid('frame');
  const agent1Id = uid('agent');
  const agent2Id = uid('agent');
  const agent3Id = uid('agent');
  const diffId = uid('diff');
  const inboxId = uid('inbox');

  const phaseCount = board.nodes.filter((n) => n.type === 'frame').length + 1;
  const phaseLabel = String(phaseCount).padStart(2, '0');

  const newFrame: FrameNode = {
    id: frameId,
    type: 'frame',
    title: `Workstream: ${effectiveTitle.slice(0, 26)}`,
    phaseLabel,
    tone: 'blue',
    createdBy: 'orchestrator',
    x: baseX,
    y: baseY,
    width: 840,
    height: 635,
    zIndex: 1,
  };

  const leadSteps = primarySkill?.checklistSteps?.length
    ? primarySkill.checklistSteps.map((label, i) => ({
        id: uid('st'),
        label,
        done: i === 0,
      }))
    : [
        { id: uid('st'), label: 'Analyze mounted workspace files & Shared Memory', done: true },
        { id: uid('st'), label: `Draft primary deliverable for ${effectiveTitle.slice(0, 24)}`, done: false },
        { id: uid('st'), label: 'Stage revision artifact for review', done: false },
      ];

  const target1 = resolveDeviceTarget(board, m1, devices, effectiveTitle);
  const target2 = resolveDeviceTarget(board, m2, devices, effectiveTitle);
  const target3 = resolveDeviceTarget(board, m3, devices, effectiveTitle);

  const effort1: EffortLevel = m1?.effortLevel ?? 'high';
  const effort2: EffortLevel = m2?.effortLevel ?? 'high';
  const effort3: EffortLevel = m3?.effortLevel ?? 'medium';

  const artifact = buildDomainArtifact(activeTeam?.domain, slug, effectiveTitle);

  const agent1: AgentNode = {
    id: agent1Id,
    type: 'agent',
    memberId: m1?.id,
    personaId: m1?.personaId,
    personaName: getPersonaName(m1),
    persona: m1?.name ?? 'Lead Member',
    roleLabel: m1?.role ?? 'Lead Specialist',
    monogram: m1?.monogram ?? 'LM',
    accentHex: m1?.accentHex ?? '#E05A47',
    cliRuntime: target1.cliRuntime,
    effortLevel: effort1,
    deviceId: target1.deviceId,
    deviceName: target1.deviceName,
    workingDir: target1.workingDir,
    equippedSkillIds: m1?.skillIds.length ? m1.skillIds : matchedSkills1.map((s) => s.id),
    title: `Lead Execution · ${m1?.role ?? 'Primary Track'}`,
    summary: `Running ${target1.cliRuntime} (--effort ${effort1}) on ${target1.deviceName} in ${target1.workingDir}.`,
    status: 'running',
    elapsedSeconds: 4,
    filesTouched: 2,
    steps: leadSteps,
    logs: [
      `Routed to ${target1.deviceName} · ${target1.workingDir}`,
      `${target1.cliRuntime} (--effort ${effort1}) · ${primarySkill?.name ?? 'Team Skill'}`,
      'Drafting primary artifact...',
    ],
    terminalLines: [
      {
        id: uid('tl'),
        time: clockTime(),
        kind: 'cmd',
        text: `[${target1.deviceName}] $ ${cliCommandPrefix(target1.cliRuntime)} --effort ${effort1} --dir ${target1.workingDir}`,
      },
      {
        id: uid('tl'),
        time: clockTime(),
        kind: 'info',
        text: `Persona: ${getPersonaName(m1) ?? 'Custom'} · Skill: ${primarySkill?.name ?? 'General'}`,
      },
      { id: uid('tl'), time: clockTime(), kind: 'patch', text: `Staging ${artifact.filePath}` },
    ],
    x: baseX + 34,
    y: baseY + 68,
    width: 356,
    height: 248,
    zIndex: 12,
  };

  const needsApproval = activeTeam?.autonomyPolicy !== 'autonomous_diff';

  const agent2: AgentNode = {
    id: agent2Id,
    type: 'agent',
    memberId: m2?.id,
    personaId: m2?.personaId,
    personaName: getPersonaName(m2),
    persona: m2?.name ?? 'Second Member',
    roleLabel: m2?.role ?? 'Supporting Specialist',
    monogram: m2?.monogram ?? 'SM',
    accentHex: m2?.accentHex ?? '#2563EB',
    cliRuntime: target2.cliRuntime,
    effortLevel: effort2,
    deviceId: target2.deviceId,
    deviceName: target2.deviceName,
    workingDir: target2.workingDir,
    equippedSkillIds: m2?.skillIds.length ? m2.skillIds : secondarySkill ? [secondarySkill.id] : [],
    title: `Structure & Decision Gate · ${m2?.role ?? 'Track 2'}`,
    summary: needsApproval
      ? `Paused on ${target2.deviceName} (${target2.cliRuntime} · ${effort2} effort); awaiting direction in Needs You.`
      : `Executing autonomously on ${target2.deviceName} (${effort2} effort).`,
    status: needsApproval ? 'needs_you' : 'running',
    elapsedSeconds: 3,
    filesTouched: 1,
    pendingGateId: needsApproval ? inboxId : undefined,
    steps: [
      { id: uid('st'), label: 'Review Shared Team Memory & guardrails', done: true },
      { id: uid('st'), label: 'Confirm scope & approach with Operator', done: !needsApproval },
      { id: uid('st'), label: 'Deliver final supporting section', done: false },
    ],
    logs: [
      `Connected to ${target2.deviceName} · ${target2.cliRuntime} (--effort ${effort2})`,
      needsApproval
        ? 'Paused: awaiting your confirmation in Needs You'
        : 'Autonomous policy active — proceeding',
    ],
    terminalLines: [
      {
        id: uid('tl'),
        time: clockTime(),
        kind: 'cmd',
        text: `[${target2.deviceName}] $ ${cliCommandPrefix(target2.cliRuntime)} --effort ${effort2} --dir ${target2.workingDir}`,
      },
      {
        id: uid('tl'),
        time: clockTime(),
        kind: needsApproval ? 'warn' : 'ok',
        text: needsApproval
          ? 'Gate triggered: awaiting Operator scope confirmation'
          : 'Auto-approved under Autonomous policy',
      },
    ],
    x: baseX + 34,
    y: baseY + 344,
    width: 356,
    height: 248,
    zIndex: 12,
  };

  const diffNode: DiffNode = {
    id: diffId,
    type: 'diff',
    filePath: artifact.filePath,
    language: artifact.language,
    summary: `Initial draft revision for ${effectiveTitle}.`,
    authorAgent: agent1.persona,
    deviceName: target1.deviceName,
    workingDir: target1.workingDir,
    sourceAgentId: agent1Id,
    reviewStatus: 'pending',
    x: baseX + 422,
    y: baseY + 68,
    width: 384,
    height: 300,
    zIndex: 12,
    lines: artifact.lines,
    comments: [],
  };

  const agent3: AgentNode = {
    id: agent3Id,
    type: 'agent',
    memberId: m3?.id,
    personaId: m3?.personaId,
    personaName: getPersonaName(m3),
    persona: m3?.name ?? 'Verifier',
    roleLabel: m3?.role ?? 'Quality & Fact Reviewer',
    monogram: m3?.monogram ?? 'VR',
    accentHex: m3?.accentHex ?? '#16A34A',
    cliRuntime: target3.cliRuntime,
    effortLevel: effort3,
    deviceId: target3.deviceId,
    deviceName: target3.deviceName,
    workingDir: target3.workingDir,
    equippedSkillIds: m3?.skillIds ?? [],
    title: `Audit & Final Verification · ${m3?.role ?? 'Review'}`,
    summary: `Gated on ${target3.deviceName} (${target3.cliRuntime} · ${effort3} effort) until draft is approved.`,
    status: 'queued',
    elapsedSeconds: 0,
    filesTouched: 0,
    steps: [
      { id: uid('st'), label: 'Verify accuracy, constraints & formatting', done: false },
      { id: uid('st'), label: 'Publish final readiness sign-off', done: false },
    ],
    logs: [`Queued on ${target3.deviceName} — awaiting upstream gates...`],
    terminalLines: [
      {
        id: uid('tl'),
        time: clockTime(),
        kind: 'info',
        text: `[${target3.deviceName}] ${target3.cliRuntime} (--effort ${effort3}) armed in ${target3.workingDir}`,
      },
    ],
    x: baseX + 422,
    y: baseY + 394,
    width: 384,
    height: 196,
    zIndex: 12,
  };

  const newEdges: CanvasEdge[] = [
    { id: uid('edge'), sourceId: goalId, targetId: agent1Id, kind: 'dependency', label: 'Lead' },
    { id: uid('edge'), sourceId: goalId, targetId: agent2Id, kind: 'dependency', label: 'Parallel' },
    { id: uid('edge'), sourceId: agent1Id, targetId: diffId, kind: 'produces', label: 'Draft' },
    { id: uid('edge'), sourceId: agent2Id, targetId: agent3Id, kind: 'dependency' },
    { id: uid('edge'), sourceId: diffId, targetId: agent3Id, kind: 'dependency', label: 'Gate' },
  ];

  const memoryNode = board.nodes.find((n) => n.type === 'memory');
  if (memoryNode) {
    newEdges.push({
      id: uid('edge'),
      sourceId: memoryNode.id,
      targetId: agent1Id,
      kind: 'context',
    });
  }

  const nextInbox = needsApproval
    ? [
        {
          id: inboxId,
          nodeId: agent2Id,
          agentName: agent2.persona,
          kind: 'question' as const,
          title: `Confirm direction for "${effectiveTitle.slice(0, 34)}"`,
          detail:
            'Before locking this workstream, choose the priority emphasis. Your decision will be pinned into Shared Team Memory for all members.',
          options: [
            'Prioritize exhaustive depth & conservative verification',
            'Balanced pace with tracked redlines for quick review',
            'Fast exploratory draft first, refine in second pass',
          ],
          status: 'open' as const,
          createdAt: 'Just now',
        },
        ...board.inboxItems,
      ]
    : board.inboxItems;

  const newActivity: ActivityItem = {
    id: uid('act'),
    actor: 'Orchestrator',
    action: `decomposed "${effectiveTitle}"`,
    detail: `Dispatched ${agent1.persona} (${effort1}), ${agent2.persona} (${effort2}), and ${agent3.persona} (${effort3}).`,
    nodeId: goalId,
    timestamp: nowLabel(),
    kind: 'handoff',
  };

  const updatedNodes: CanvasNode[] = board.nodes.map((node) => {
    if (node.id === goalId && node.type === 'goal') {
      return {
        ...node,
        title: effectiveTitle,
        prompt: effectivePrompt,
        status: 'orchestrating',
        targetBranch: node.targetBranch || `workstream/${slug}`,
        spawnedTaskIds: [agent1Id, agent2Id, agent3Id],
      };
    }
    return node;
  });

  return {
    board: {
      ...board,
      nodes: [...updatedNodes, newFrame, agent1, agent2, diffNode, agent3],
      edges: [...board.edges, ...newEdges],
      inboxItems: nextInbox,
      activities: [newActivity, ...board.activities],
      updatedAt: nowLabel(),
    },
    spawnedIds: [agent1Id, agent2Id, agent3Id],
    diffId,
    frameId,
  };
}

export interface OrchestratorResult {
  board: Board;
  updatedTeams?: AgentTeam[];
  focusNodeId?: string;
  toast?: { title: string; detail?: string; tone?: 'default' | 'success' | 'warning' };
}

function parseEffortFromText(lower: string): EffortLevel | undefined {
  if (/\bmax(imum)?(\s+effort)?\b/.test(lower)) return 'max';
  if (/\bhigh(\s+effort)?\b/.test(lower)) return 'high';
  if (/\b(medium|med|balanced)(\s+effort)?\b/.test(lower)) return 'medium';
  if (/\b(low|fast|quick)(\s+effort)?\b/.test(lower)) return 'low';
  return undefined;
}

function parseCliFromText(lower: string): RuntimeEngine | undefined {
  if (lower.includes('claude')) return 'Claude Code';
  if (lower.includes('antigravity')) return 'Antigravity CLI';
  if (lower.includes('gemini')) return 'Gemini CLI';
  if (lower.includes('codex')) return 'Codex CLI';
  if (lower.includes('opencode')) return 'OpenCode';
  if (lower.includes('qa runner')) return 'QA Runner';
  return undefined;
}

/**
 * Omnipotent Workspace Orchestrator Engine:
 * Controls EVERYTHING in the workspace via natural conversation:
 * - Switch active teams
 * - Add new custom members to the active team (with CLI, effort, persona & skills)
 * - Change any member's CLI runtime or reasoning effort level
 * - Mount / unmount folders from paired client devices
 * - Approve pending drafts / resolve inbox gates
 * - Create spatial frames, sticky notes, pin Shared Memory, or Auto-Tidy layout
 * - Pause / resume execution
 * - Standup & cross-device status report
 * - Create & decompose full goals
 * - Add individual tasks to specific team members
 * - Mid-flight team steering & requirement pivots
 */
function collectOrchestratorFramesForRemoval(
  board: Board,
  relatedIds: Set<string>,
  removingLastGoal: boolean
): FrameNode[] {
  const framesToRemove: FrameNode[] = [];
  for (const node of board.nodes) {
    if (node.type !== 'frame') continue;
    // Preserve frames explicitly created by the Operator
    if (node.createdBy === 'operator') continue;

    const inside = board.nodes.filter((c) => isNodeInsideFrame(c, node));
    const hasRelated = inside.some((c) => relatedIds.has(c.id));
    const hasOtherActiveWork = inside.some(
      (c) =>
        !relatedIds.has(c.id) &&
        (c.type === 'goal' || c.type === 'agent' || c.type === 'diff')
    );

    if ((hasRelated && !hasOtherActiveWork) || (removingLastGoal && !hasOtherActiveWork)) {
      framesToRemove.push(node);
    }
  }
  return framesToRemove;
}

export function closeGoalOnBoard(
  board: Board,
  goalId: string,
  teamName = 'Active Team'
): { board: Board; archived?: ArchivedGoal } {
  const goalNode = board.nodes.find(
    (n): n is GoalNode => n.id === goalId && n.type === 'goal'
  );
  if (!goalNode) return { board };

  // Collect all spawned & downstream connected agents + their produced diffs
  const relatedIds = new Set<string>([goalId, ...goalNode.spawnedTaskIds]);
  let expanded = true;
  while (expanded) {
    expanded = false;
    for (const edge of board.edges) {
      if (relatedIds.has(edge.sourceId) && !relatedIds.has(edge.targetId)) {
        const target = board.nodes.find((n) => n.id === edge.targetId);
        if (target && (target.type === 'agent' || target.type === 'diff')) {
          relatedIds.add(target.id);
          expanded = true;
        }
      }
    }
  }

  const remainingGoalsCount = board.nodes.filter(
    (n) => n.type === 'goal' && n.id !== goalId
  ).length;

  // Also capture ALL Orchestrator-created spatial frames tied to this goal (so the board stays spotless)
  const archivedFrames = collectOrchestratorFramesForRemoval(
    board,
    relatedIds,
    remainingGoalsCount === 0
  );
  archivedFrames.forEach((f) => relatedIds.add(f.id));

  const archivedTasks = board.nodes.filter(
    (n): n is AgentNode => n.type === 'agent' && relatedIds.has(n.id)
  );
  const archivedOutputs = board.nodes.filter(
    (n): n is DiffNode => n.type === 'diff' && relatedIds.has(n.id)
  );
  const archivedEdges = board.edges.filter(
    (e) => relatedIds.has(e.sourceId) || relatedIds.has(e.targetId)
  );
  const archivedActivities = board.activities.filter(
    (a) => a.nodeId && relatedIds.has(a.nodeId)
  );
  const archivedMessages = board.chatMessages.filter((m) => m.goalId === goalId);

  const archivedRecord: ArchivedGoal = {
    id: uid('arch'),
    goal: { ...goalNode, status: 'complete' },
    closedAt: nowLabel(),
    teamName,
    summaryNote: `Closed with ${archivedTasks.length} task${archivedTasks.length === 1 ? '' : 's'}, ${archivedOutputs.length} output${archivedOutputs.length === 1 ? '' : 's'}, and ${archivedFrames.length} spatial frame${archivedFrames.length === 1 ? '' : 's'} cleared from canvas.`,
    tasks: archivedTasks,
    outputs: archivedOutputs,
    edges: archivedEdges,
    frame: archivedFrames[0],
    frames: archivedFrames,
    activities: archivedActivities,
    messages: archivedMessages,
  };

  const remainingNodes = board.nodes.filter((n) => !relatedIds.has(n.id));
  const remainingEdges = board.edges.filter(
    (e) => !relatedIds.has(e.sourceId) && !relatedIds.has(e.targetId)
  );
  const remainingInbox = board.inboxItems.filter((i) => !relatedIds.has(i.nodeId));

  const archiveActivity: ActivityItem = {
    id: uid('act'),
    actor: 'Orchestrator',
    action: `closed & archived goal "${goalNode.title}"`,
    detail: archivedRecord.summaryNote,
    timestamp: nowLabel(),
    kind: 'system',
  };

  return {
    archived: archivedRecord,
    board: {
      ...board,
      nodes: remainingNodes,
      edges: remainingEdges,
      inboxItems: remainingInbox,
      archivedGoals: [archivedRecord, ...(board.archivedGoals ?? [])],
      activities: [archiveActivity, ...board.activities],
      updatedAt: nowLabel(),
    },
  };
}

export function disbandGoalOnBoard(
  board: Board,
  goalId: string
): {
  board: Board;
  goalTitle?: string;
  removedPods: number;
  removedOutputs: number;
  removedFrames: number;
} {
  const goalNode = board.nodes.find(
    (n): n is GoalNode => n.id === goalId && n.type === 'goal'
  );
  if (!goalNode) {
    return { board, removedPods: 0, removedOutputs: 0, removedFrames: 0 };
  }

  const relatedIds = new Set<string>([goalId, ...goalNode.spawnedTaskIds]);
  let expanded = true;
  while (expanded) {
    expanded = false;
    for (const edge of board.edges) {
      if (relatedIds.has(edge.sourceId) && !relatedIds.has(edge.targetId)) {
        const target = board.nodes.find((n) => n.id === edge.targetId);
        if (target && (target.type === 'agent' || target.type === 'diff')) {
          relatedIds.add(target.id);
          expanded = true;
        }
      }
    }
  }

  const remainingGoalsCount = board.nodes.filter(
    (n) => n.type === 'goal' && n.id !== goalId
  ).length;
  const framesToRemove = collectOrchestratorFramesForRemoval(
    board,
    relatedIds,
    remainingGoalsCount === 0
  );
  framesToRemove.forEach((f) => relatedIds.add(f.id));

  const removedPods = board.nodes.filter(
    (n) => n.type === 'agent' && relatedIds.has(n.id)
  ).length;
  const removedOutputs = board.nodes.filter(
    (n) => n.type === 'diff' && relatedIds.has(n.id)
  ).length;

  const remainingNodes = board.nodes.filter((n) => !relatedIds.has(n.id));
  const remainingEdges = board.edges.filter(
    (e) => !relatedIds.has(e.sourceId) && !relatedIds.has(e.targetId)
  );
  const remainingInbox = board.inboxItems.filter((i) => !relatedIds.has(i.nodeId));

  return {
    goalTitle: goalNode.title,
    removedPods,
    removedOutputs,
    removedFrames: framesToRemove.length,
    board: {
      ...board,
      nodes: remainingNodes,
      edges: remainingEdges,
      inboxItems: remainingInbox,
      activities: [
        {
          id: uid('act'),
          actor: 'Orchestrator',
          action: `disbanded goal "${goalNode.title}" mid-flight`,
          detail: `Cancelled ${removedPods} pod${removedPods === 1 ? '' : 's'}, ${removedOutputs} draft${removedOutputs === 1 ? '' : 's'}, and ${framesToRemove.length} spatial frame${framesToRemove.length === 1 ? '' : 's'}.`,
          timestamp: nowLabel(),
          kind: 'steer',
        },
        ...board.activities,
      ],
      updatedAt: nowLabel(),
    },
  };
}

export function disbandTaskOnBoard(
  board: Board,
  agentId: string
): {
  board: Board;
  removedAgent?: AgentNode;
  removedFrames: number;
} {
  const agent = board.nodes.find(
    (n): n is AgentNode => n.id === agentId && n.type === 'agent'
  );
  if (!agent) return { board, removedFrames: 0 };

  const removeIds = new Set<string>([agentId]);

  // Also check if any Orchestrator-created frame now has zero remaining goal/agent/diff work inside it
  const framesToRemove = collectOrchestratorFramesForRemoval(board, removeIds, false);
  framesToRemove.forEach((f) => removeIds.add(f.id));

  const nextNodes = board.nodes
    .filter((n) => !removeIds.has(n.id))
    .map((n) => {
      if (n.type === 'goal' && n.spawnedTaskIds.includes(agentId)) {
        return {
          ...n,
          spawnedTaskIds: n.spawnedTaskIds.filter((id) => id !== agentId),
        };
      }
      return n;
    });

  const nextEdges = board.edges.filter(
    (e) => !removeIds.has(e.sourceId) && !removeIds.has(e.targetId)
  );
  const nextInbox = board.inboxItems.filter((i) => !removeIds.has(i.nodeId));

  return {
    removedAgent: agent,
    removedFrames: framesToRemove.length,
    board: {
      ...board,
      nodes: nextNodes,
      edges: nextEdges,
      inboxItems: nextInbox,
      activities: [
        {
          id: uid('act'),
          actor: 'Orchestrator',
          action: `disbanded ${agent.persona}'s task mid-flight`,
          detail: `Cancelled "${agent.title}" and unwired dependencies.`,
          timestamp: nowLabel(),
          kind: 'steer',
        },
        ...board.activities,
      ],
      updatedAt: nowLabel(),
    },
  };
}

export function reopenArchivedGoalOnBoard(board: Board, archivedId: string): Board {
  const archived = (board.archivedGoals ?? []).find((a) => a.id === archivedId);
  if (!archived) return board;

  const existingIds = new Set(board.nodes.map((n) => n.id));
  const archivedFrameList = archived.frames?.length
    ? archived.frames
    : archived.frame
      ? [archived.frame]
      : [];

  const restoredNodes: CanvasNode[] = [
    ...archivedFrameList.filter((f) => !existingIds.has(f.id)),
    ...(!existingIds.has(archived.goal.id)
      ? [{ ...archived.goal, status: 'orchestrating' as const }]
      : []),
    ...archived.tasks.filter((t) => !existingIds.has(t.id)),
    ...archived.outputs.filter((o) => !existingIds.has(o.id)),
  ];

  const existingEdgeIds = new Set(board.edges.map((e) => e.id));
  const restoredEdges = archived.edges.filter((e) => !existingEdgeIds.has(e.id));

  return {
    ...board,
    nodes: [...board.nodes, ...restoredNodes],
    edges: [...board.edges, ...restoredEdges],
    archivedGoals: (board.archivedGoals ?? []).filter((a) => a.id !== archivedId),
    activities: [
      {
        id: uid('act'),
        actor: 'Orchestrator',
        action: `reopened goal "${archived.goal.title}" onto canvas`,
        detail: `Restored ${archived.tasks.length} tasks, ${archived.outputs.length} outputs, and ${archivedFrameList.length} frame${archivedFrameList.length === 1 ? '' : 's'}`,
        nodeId: archived.goal.id,
        timestamp: nowLabel(),
        kind: 'system',
      },
      ...board.activities,
    ],
    updatedAt: nowLabel(),
  };
}

export interface SuggestedAgentProfile {
  id: string;
  name: string;
  role: string;
  personaId: string;
  personaName: string;
  skillIds: string[];
  cliRuntime: RuntimeEngine;
  effortLevel: EffortLevel;
  reason: string;
  chatCommand: string;
}

export interface ContextActionSuggestion {
  id: string;
  label: string;
  prompt: string;
  kind: 'unblock' | 'steer' | 'disband' | 'close' | 'inquiry';
}

export function computeContextAwareSuggestions(
  board: Board,
  activeTeam: AgentTeam | undefined,
  personas: PersonaProfile[],
  skills: Skill[],
  devices: ClientDevice[],
  simMode = false
): {
  agentSuggestions: SuggestedAgentProfile[];
  actionSuggestions: ContextActionSuggestion[];
} {
  const activeGoals = board.nodes.filter((n): n is GoalNode => n.type === 'goal');
  const activeAgents = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
  const activeDiffs = board.nodes.filter((n): n is DiffNode => n.type === 'diff');
  const openInbox = board.inboxItems.filter((i) => i.status === 'open');
  const members = activeTeam?.members ?? [];

  // Build workspace context corpus from goals, mounted folders, active team mission, and tasks
  const mountedContextParts: string[] = [];
  for (const m of board.mountedDirectories ?? []) {
    const dev = devices.find((d) => d.id === m.deviceId);
    const dir = dev?.directories.find((d) => d.id === m.directoryId);
    if (dev && dir) {
      mountedContextParts.push(`${dir.repoName} ${dir.path} ${dir.stack}`);
    }
  }
  const corpus = [
    board.name,
    board.subtitle,
    activeTeam?.name ?? '',
    activeTeam?.domain ?? '',
    activeTeam?.mission ?? '',
    ...activeGoals.map((g) => `${g.title} ${g.prompt}`),
    ...activeAgents.map((a) => `${a.title} ${a.summary}`),
    ...mountedContextParts,
  ]
    .join(' ')
    .toLowerCase();

  // Suggest Library personas not yet represented on the active team
  const existingPersonaIds = new Set(members.map((m) => m.personaId).filter(Boolean));
  const candidateNames = ['Nora', 'Devon', 'Sienna', 'Rafael', 'Tessa', 'Liam', 'Amara', 'Julian'];

  const scoredPersonas = !activeTeam
    ? []
    : personas
    .filter((p) => !existingPersonaIds.has(p.id))
    .map((p, idx) => {
      let score = 0;
      const reasons: string[] = [];

      if (activeTeam && p.domain === activeTeam.domain) {
        score += 6;
        reasons.push(`Fits ${activeTeam.domain} team`);
      }

      const words = `${p.name} ${p.archetype} ${p.instructions}`
        .toLowerCase()
        .split(/[^a-z0-9]+/)
        .filter((w) => w.length > 4);
      const matchedWord = words.find((w) => corpus.includes(w));
      if (matchedWord) {
        score += 4;
        reasons.push(`Matches "${matchedWord}" context`);
      }

      const recSkills = skills.filter((s) => p.recommendedSkillIds.includes(s.id));
      const matchedSkill = recSkills.find((s) =>
        s.triggers.some((tr) => corpus.includes(tr.toLowerCase()))
      );
      if (matchedSkill) {
        score += 5;
        reasons.push(`Brings ${matchedSkill.name}`);
      }

      if (openInbox.length > 0 && /audit|review|verify|critic|fact|cite|qa/i.test(`${p.name} ${p.archetype}`)) {
        score += 3;
        reasons.push('Helps clear review bottlenecks');
      }

      const suggestedName = candidateNames[(members.length + idx) % candidateNames.length];
      const onlineClis = devices
        .filter((d) => d.status !== 'offline')
        .flatMap((d) => d.installedClis);
      const effortCli: RuntimeEngine =
        p.defaultEffort === 'max'
          ? onlineClis.includes('Claude Code')
            ? 'Claude Code'
            : 'Gemini CLI'
          : onlineClis.includes('Gemini CLI')
            ? 'Gemini CLI'
            : onlineClis[0] ?? 'Claude Code';
      const preferredCli = personaRuntimeDefaults(p, devices, effortCli).cliRuntime;

      return {
        score,
        suggestion: {
          id: `sug-${p.id}`,
          name: suggestedName,
          role: p.archetype || p.name,
          personaId: p.id,
          personaName: p.name,
          skillIds: p.recommendedSkillIds,
          cliRuntime: preferredCli,
          effortLevel: p.defaultEffort,
          reason: reasons.slice(0, 2).join(' · ') || `Library ${p.domain} specialist`,
          chatCommand: `Add team member named ${suggestedName} as ${p.name} using ${preferredCli} at ${p.defaultEffort} effort`,
        } satisfies SuggestedAgentProfile,
      };
    })
    .sort((a, b) => b.score - a.score)
    .slice(0, 3)
    .map((x) => x.suggestion);

  // Build context-aware Orchestrator action suggestions
  const actionSuggestions: ContextActionSuggestion[] = [];

  if (openInbox.length > 0) {
    const first = openInbox[0];
    actionSuggestions.push({
      id: 'act-why-blocked',
      label: `Why is ${first.agentName} waiting?`,
      prompt: `What is ${first.agentName} waiting on right now?`,
      kind: 'inquiry',
    });
    actionSuggestions.push({
      id: 'act-approve-all',
      label: `Approve pending (${openInbox.length})`,
      prompt: 'Approve all pending drafts and clear open gates',
      kind: 'unblock',
    });
  }

  const runningPod = activeAgents.find((a) => a.status === 'running' || a.status === 'revising');
  if (runningPod) {
    if (runningPod.effortLevel !== 'max') {
      actionSuggestions.push({
        id: 'act-bump-effort',
        label: `Bump ${runningPod.persona} → Max`,
        prompt: `Set ${runningPod.persona} to max effort`,
        kind: 'steer',
      });
    }
    actionSuggestions.push({
      id: 'act-disband-task',
      label: `Disband ${runningPod.persona}'s task`,
      prompt: `Disband ${runningPod.persona}'s task mid-flight`,
      kind: 'disband',
    });
  }

  const pendingDiff = activeDiffs.find((d) => d.reviewStatus !== 'approved');
  if (pendingDiff && actionSuggestions.length < 4) {
    const fname = pendingDiff.filePath.split('/').pop() || pendingDiff.filePath;
    actionSuggestions.push({
      id: 'act-summarize-diff',
      label: `Summarize ${fname}?`,
      prompt: `Summarize the current outputs and review status?`,
      kind: 'inquiry',
    });
  }

  const activeGoal = activeGoals[0];
  if (activeGoal) {
    if (activeGoal.status === 'complete') {
      actionSuggestions.unshift({
        id: 'act-close-goal',
        label: 'Close & archive goal',
        prompt: 'Close this goal and archive it cleanly',
        kind: 'close',
      });
    } else if (actionSuggestions.length < 4) {
      actionSuggestions.push({
        id: 'act-disband-goal',
        label: 'Disband active goal',
        prompt: `Disband goal "${activeGoal.title}" mid-flight`,
        kind: 'disband',
      });
    }
  } else if (simMode && activeTeam) {
    actionSuggestions.push({
      id: 'act-new-goal',
      label: 'Launch new goal',
      prompt: `Create a new goal for ${activeTeam.name}`,
      kind: 'steer',
    });
  }

  return {
    agentSuggestions: scoredPersonas,
    actionSuggestions: actionSuggestions.slice(0, 4),
  };
}

export interface OrchestratorOptions {
  replyToMessageId?: string;
  goalId?: string;
  attachmentIds?: string[];
}

function isNonMutatingInquiry(lower: string): boolean {
  const hasMutationVerb =
    /\b(create|new goal|launch goal|start a goal|add a? ?task|add a? ?(new )?(team )?(member|agent|crew)|hire|pivot|steer|switch team|change team|activate|set .*effort|change .*effort|switch .*to|mount|unmount|approve|pause|stop all|halt|resume|unpause|close( this| the)? goal|archive( this| the)? goal|disband|cancel( the| this| active)? (goal|task|pod)|abort( the| this| active)? (goal|task|pod)|scrap( the| this)? (goal|task)|kill( the| this)? (goal|task|pod)|terminate|drop( the| this)? (goal|task|pod)|auto-?tidy|tidy|create a? ?frame|add a? ?sticky|pin to memory|draft a new|build a new|implement a new|assign|spin up)\b/.test(
      lower
    );
  if (hasMutationVerb) return false;

  return (
    lower.endsWith('?') ||
    /^(what|why|how|who|when|where|which|explain|compare|summarize|tell me|can you explain|is |are |do |does |did |list |show me|standup|status|summary|progress|report|what'?s left)\b/.test(
      lower
    )
  );
}

function buildThreadedInquiryReply(
  board: Board,
  text: string,
  activeTeam: AgentTeam | undefined,
  devices: ClientDevice[]
): { replyText: string; actions: ChatActionRef[] } {
  const lower = text.toLowerCase();
  const agents = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
  const diffs = board.nodes.filter((n): n is DiffNode => n.type === 'diff');
  const memories = board.nodes.filter((n): n is MemoryNode => n.type === 'memory');
  const goals = board.nodes.filter((n): n is GoalNode => n.type === 'goal');
  const openInbox = board.inboxItems.filter((i) => i.status === 'open');
  const archived = board.archivedGoals ?? [];

  const actions: ChatActionRef[] = [];

  // Check if asking about a specific team member or agent
  const mentionedAgent = agents.find((a) => lower.includes(a.persona.toLowerCase()));
  if (mentionedAgent) {
    const doneSteps = mentionedAgent.steps.filter((s) => s.done).length;
    actions.push({ label: `${mentionedAgent.persona} Pod`, nodeId: mentionedAgent.id });
    return {
      replyText: `${mentionedAgent.persona} (${mentionedAgent.roleLabel || 'Member'}) is currently ${mentionedAgent.status.replace('_', ' ')} on "${mentionedAgent.title}" (${doneSteps}/${mentionedAgent.steps.length} steps complete). Runtime: ${mentionedAgent.cliRuntime || 'Agent'} at ${(mentionedAgent.effortLevel || 'medium').toUpperCase()} effort on ${mentionedAgent.deviceName || 'Hub'} (${mentionedAgent.workingDir || '~/workspace'}). Latest log: "${mentionedAgent.logs[mentionedAgent.logs.length - 1] || mentionedAgent.summary}".`,
      actions,
    };
  }

  // Check if asking about Memory / rules / limits / constraints / guardrails
  if (/\b(memory|rule|limit|constraint|budget|curfew|guardrail|bluebook|word|policy|decision)\b/.test(lower)) {
    const entries = memories.flatMap((m) => m.entries);
    if (memories[0]) actions.push({ label: memories[0].title, nodeId: memories[0].id });
    const topRules = entries
      .slice(0, 3)
      .map((e) => `• [${e.category}] ${e.text}`)
      .join('\n');
    return {
      replyText:
        entries.length > 0
          ? `Here are the active rules and decisions pinned in Shared Memory (no active work was changed):\n${topRules}`
          : 'No rules are pinned in Shared Memory yet. Ask me to pin any rule or constraint whenever you are ready.',
      actions,
    };
  }

  // Check if asking about devices / folders / CLIs
  if (/\b(device|machine|computer|laptop|folder|mounted|cli|claude|gemini|antigravity|codex)\b/.test(lower)) {
    const mountedList = (board.mountedDirectories ?? [])
      .map((m) => {
        const d = devices.find((x) => x.id === m.deviceId);
        const dir = d?.directories.find((x) => x.id === m.directoryId);
        return d && dir ? `${d.name} (${dir.path})` : null;
      })
      .filter(Boolean);
    const roster = (activeTeam?.members ?? [])
      .map((m) => `${m.name}: ${m.cliRuntime} @ ${m.effortLevel.toUpperCase()}`)
      .join(' · ');
    return {
      replyText: `Connected workspace folders: ${mountedList.join(', ') || 'None mounted'}. Team CLI & effort assignments: ${roster || 'No members assigned'}.`,
      actions,
    };
  }

  // Check if asking about outputs / artifacts / drafts / diffs
  if (/\b(output|artifact|draft|diff|brief|script|file|redline)\b/.test(lower)) {
    if (diffs[0]) actions.push({ label: diffs[0].filePath.split('/').pop() || 'Output', nodeId: diffs[0].id });
    const summary = diffs
      .map((d) => `${d.filePath} (${d.reviewStatus}, by ${d.authorAgent})`)
      .join('; ');
    return {
      replyText:
        diffs.length > 0
          ? `Active outputs on the board: ${summary}. You also have ${archived.reduce((sum, a) => sum + a.outputs.length, 0)} archived output(s) preserved in Workspace History.`
          : 'There are no active output files on the canvas right now.',
      actions,
    };
  }

  // General informational / standup / explanation reply
  if (openInbox[0]) actions.push({ label: `Blocker: ${openInbox[0].agentName}`, nodeId: openInbox[0].nodeId });
  if (goals[0]) actions.push({ label: 'Active Goal', nodeId: goals[0].id });
  const running = agents.filter((a) => a.status === 'running' || a.status === 'revising');
  const done = agents.filter((a) => a.status === 'done');
  return {
    replyText: `Info summary (no tasks modified): ${goals.length} active goal${goals.length === 1 ? '' : 's'} & ${archived.length} closed goal${archived.length === 1 ? '' : 's'} under ${activeTeam?.name ?? 'Active Team'}. Currently ${done.length}/${agents.length} pods done, ${running.length} active, ${diffs.length} output${diffs.length === 1 ? '' : 's'}, and ${openInbox.length} open item${openInbox.length === 1 ? '' : 's'} in Needs You.${openInbox[0] ? ` Next decision needed: "${openInbox[0].title}".` : ''}`,
    actions,
  };
}

export function processOrchestratorMessage(
  board: Board,
  rawText: string,
  teams: AgentTeam[],
  personas: PersonaProfile[],
  skills: Skill[],
  devices: ClientDevice[] = [],
  options: OrchestratorOptions = {}
): OrchestratorResult {
  const text = rawText.trim();
  if (!text) return { board };

  const lower = text.toLowerCase();
  const activeTeam = teams.find((t) => t.id === board.activeTeamId) ?? teams[0];
  const members = activeTeam?.members ?? [];

  const activeGoals = board.nodes.filter((n): n is GoalNode => n.type === 'goal');
  const contextGoal =
    (options.goalId && activeGoals.find((g) => g.id === options.goalId)) ||
    activeGoals.find((g) => lower.includes(g.title.toLowerCase().slice(0, 14))) ||
    activeGoals[0];

  const isThreadedInquiry = Boolean(options.replyToMessageId) || isNonMutatingInquiry(lower);

  const operatorMsg: ChatMessage = {
    id: uid('chat'),
    sender: 'operator',
    text,
    timestamp: nowLabel(),
    category: isThreadedInquiry ? 'inquiry' : contextGoal ? 'goal' : 'standalone',
    goalId: contextGoal?.id,
    goalTitle: contextGoal?.title,
    parentMessageId: options.replyToMessageId,
  };

  // 0. NON-MUTATING INQUIRY / THREADED REPLY (does NOT modify any running work!)
  if (isThreadedInquiry) {
    const { replyText, actions } = buildThreadedInquiryReply(board, text, activeTeam, devices);
    const parentId = options.replyToMessageId ?? operatorMsg.id;
    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'inquiry',
      goalId: contextGoal?.id,
      goalTitle: contextGoal?.title,
      parentMessageId: parentId,
      intentTag: 'Inquiry',
      timestamp: nowLabel(),
      text: replyText,
      actions,
    };
    return {
      board: {
        ...board,
        chatMessages: [...board.chatMessages, operatorMsg, reply],
      },
    };
  }

  // 0.5 CLOSE & ARCHIVE GOAL VIA CHAT
  if (/\b(close( this| the| active)? goal|archive( this| the| active)? goal|finish and close)\b/.test(lower)) {
    const targetGoal = contextGoal;
    if (targetGoal) {
      const closed = closeGoalOnBoard(board, targetGoal.id, activeTeam?.name);
      const reply: ChatMessage = {
        id: uid('chat'),
        sender: 'orchestrator',
        category: 'goal',
        goalId: targetGoal.id,
        goalTitle: targetGoal.title,
        intentTag: 'Archive',
        timestamp: nowLabel(),
        text: `Closed and archived "${targetGoal.title}". Cleared its pods, outputs, and Orchestrator spatial frames from the live canvas so your board stays clean—everything remains browsable in Workspace History.`,
      };
      return {
        board: {
          ...closed.board,
          chatMessages: [...closed.board.chatMessages, operatorMsg, reply],
        },
        toast: {
          title: 'Goal closed & archived',
          detail: targetGoal.title,
          tone: 'success',
        },
      };
    }
  }

  // 0.75 DISBAND GOAL OR TASK MID-FLIGHT VIA CHAT
  if (/\b(disband|abort|scrap|terminate|cancel( the| this| active)? (goal|task|pod)|kill( the| this)? (goal|task|pod)|drop( the| this)? (goal|task|pod)|remove( the| this)? (goal|task|pod))\b/.test(lower)) {
    const activeAgentPods = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
    const explicitGoalIntent = /\bgoal\b/.test(lower);
    const matchedPod = activeAgentPods.find(
      (a) =>
        lower.includes(a.persona.toLowerCase()) ||
        (a.roleLabel && lower.includes(a.roleLabel.toLowerCase())) ||
        a.title
          .toLowerCase()
          .split(/\s+/)
          .some((word) => word.length > 4 && lower.includes(word))
    );

    if (!explicitGoalIntent && (matchedPod || /\b(task|pod|agent)\b/.test(lower))) {
      const targetPod =
        matchedPod ??
        activeAgentPods.find((a) => a.status === 'running' || a.status === 'revising' || a.status === 'needs_you') ??
        activeAgentPods[0];

      if (targetPod) {
        const result = disbandTaskOnBoard(board, targetPod.id);
        const reply: ChatMessage = {
          id: uid('chat'),
          sender: 'orchestrator',
          category: contextGoal ? 'goal' : 'workspace',
          goalId: contextGoal?.id,
          goalTitle: contextGoal?.title,
          intentTag: 'Disband',
          timestamp: nowLabel(),
          text: `Disbanded ${targetPod.persona}'s task ("${targetPod.title}") mid-flight. Terminated the active pod, cleared its pending gates, and unwired its dependencies${result.removedFrames > 0 ? ` along with ${result.removedFrames} empty Orchestrator frame` : ''}.`,
        };
        return {
          board: {
            ...result.board,
            chatMessages: [...result.board.chatMessages, operatorMsg, reply],
          },
          toast: {
            title: `Disbanded ${targetPod.persona}'s task`,
            detail: targetPod.title,
            tone: 'warning',
          },
        };
      }
    }

    const targetGoal =
      activeGoals.find((g) => lower.includes(g.title.toLowerCase().slice(0, 12))) ?? contextGoal;

    if (targetGoal) {
      const result = disbandGoalOnBoard(board, targetGoal.id);
      const reply: ChatMessage = {
        id: uid('chat'),
        sender: 'orchestrator',
        category: 'goal',
        goalId: targetGoal.id,
        goalTitle: targetGoal.title,
        intentTag: 'Disband',
        timestamp: nowLabel(),
        text: `Disbanded goal "${targetGoal.title}" mid-flight. Cancelled ${result.removedPods} pod${result.removedPods === 1 ? '' : 's'}, ${result.removedOutputs} draft${result.removedOutputs === 1 ? '' : 's'}, and removed ${result.removedFrames} Orchestrator spatial frame${result.removedFrames === 1 ? '' : 's'} from the canvas.`,
      };
      return {
        board: {
          ...result.board,
          chatMessages: [...result.board.chatMessages, operatorMsg, reply],
        },
        toast: {
          title: 'Goal disbanded mid-flight',
          detail: targetGoal.title,
          tone: 'warning',
        },
      };
    }
  }

  // A. AUTO-TIDY / ORGANIZE WORKSPACE (can also chain with approve)
  const wantsTidy = /\b(auto-?tidy|tidy( the)? (board|canvas|workspace|layout)|clean up layout|organize( the)? board)\b/.test(
    lower
  );
  const wantsApproveAll = /\b(approve all|approve pending|approve drafts|approve diffs|approve gates|clear inbox)\b/.test(
    lower
  );

  if (wantsApproveAll) {
    let approvedDiffs = 0;
    let resolvedGates = 0;
    const nextNodes = board.nodes.map((n) => {
      if (n.type === 'diff' && n.reviewStatus !== 'approved') {
        approvedDiffs += 1;
        return { ...n, reviewStatus: 'approved' as const };
      }
      if (n.type === 'agent' && n.status === 'needs_you') {
        resolvedGates += 1;
        return {
          ...n,
          status: 'running' as const,
          pendingGateId: undefined,
          logs: [...n.logs.slice(-2), 'Approved via Orchestrator chat command'],
        };
      }
      return n;
    });
    const nextInbox = board.inboxItems.map((i) =>
      i.status === 'open'
        ? { ...i, status: 'resolved' as const, resolution: 'Approved via Orchestrator chat' }
        : i
    );

    let nextBoard: Board = {
      ...board,
      nodes: nextNodes,
      inboxItems: nextInbox,
      activities: [
        {
          id: uid('act'),
          actor: 'Orchestrator',
          action: `approved ${approvedDiffs} draft${approvedDiffs === 1 ? '' : 's'} & cleared ${resolvedGates} gate${resolvedGates === 1 ? '' : 's'}`,
          detail: wantsTidy ? 'Also auto-tidied the spatial layout.' : 'Downstream queued agents unblocked.',
          timestamp: nowLabel(),
          kind: 'gate',
        },
        ...board.activities,
      ],
      updatedAt: nowLabel(),
    };
    if (wantsTidy) nextBoard = autoTidyBoard(nextBoard);

    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'workspace',
      goalId: contextGoal?.id,
      goalTitle: contextGoal?.title,
      intentTag: 'Approval',
      timestamp: nowLabel(),
      text: `Done—approved ${approvedDiffs} pending artifact${approvedDiffs === 1 ? '' : 's'} and cleared ${resolvedGates} open gate${resolvedGates === 1 ? '' : 's'} so downstream pods can proceed.${wantsTidy ? ' I also auto-tidied the spatial frames and cards.' : ''}`,
    };
    return {
      board: {
        ...nextBoard,
        chatMessages: [...board.chatMessages, operatorMsg, reply],
      },
      toast: { title: 'Workspace approvals cleared', tone: 'success' },
    };
  }

  // B. SWITCH ACTIVE TEAM
  if (/\b(switch team|change team|use( the)? .*team|activate( the)? .*team|switch to( the)? .*squad|switch to( the)? .*crew)\b/.test(lower)) {
    const targetTeam = teams.find(
      (t) =>
        lower.includes(t.name.toLowerCase()) ||
        lower.includes(t.domain.toLowerCase()) ||
        (lower.includes('film') && t.domain === 'Film & Media') ||
        (lower.includes('law') && t.domain === 'Legal') ||
        (lower.includes('legal') && t.domain === 'Legal') ||
        ((lower.includes('code') || lower.includes('eng')) && t.domain === 'Engineering')
    );

    if (targetTeam) {
      const memberSummary = targetTeam.members
        .map((m) => `${m.name} (${m.role} · ${m.cliRuntime} · ${m.effortLevel})`)
        .join(', ');
      const reply: ChatMessage = {
        id: uid('chat'),
        sender: 'orchestrator',
        category: 'workspace',
        intentTag: 'Team',
        timestamp: nowLabel(),
        text: `Switched the active workspace squad to "${targetTeam.name}" (${targetTeam.domain}). Active roster: ${memberSummary}.`,
      };
      return {
        board: {
          ...board,
          activeTeamId: targetTeam.id,
          activities: [
            {
              id: uid('act'),
              actor: 'Orchestrator',
              action: `switched active team to ${targetTeam.name}`,
              detail: `${targetTeam.members.length} members ready`,
              timestamp: nowLabel(),
              kind: 'system',
            },
            ...board.activities,
          ],
          chatMessages: [...board.chatMessages, operatorMsg, reply],
          updatedAt: nowLabel(),
        },
        toast: { title: 'Active team switched', detail: targetTeam.name, tone: 'success' },
      };
    }
  }

  // C. ADD A NEW TEAM MEMBER DIRECTLY TO ACTIVE TEAM
  if (/\b(add a? ?(new )?(team )?(member|agent|crew)|hire a?)\b/.test(lower)) {
    const nameMatch = text.match(/(?:named|called)\s+([A-Z][a-zA-Z0-9_-]+)/i);
    const roleMatch = text.match(/(?:as|for|role)\s+(?:a\s+|an\s+)?([a-zA-Z0-9\s&-]{3,32}?)(?=\s+(?:using|with|at|on|$))/i);
    const newName = nameMatch?.[1]
      ? nameMatch[1].charAt(0).toUpperCase() + nameMatch[1].slice(1)
      : 'Taylor';
    const newRole = roleMatch?.[1]?.trim() || 'Specialist Contributor';
    const namedCli = parseCliFromText(lower);
    const matchedPersona =
      personas.find((p) => lower.includes(p.name.toLowerCase())) ??
      personas.find((p) => p.archetype && lower.includes(p.archetype.toLowerCase())) ??
      personas.find((p) => p.domain === activeTeam?.domain) ??
      personas[0];
    const defaults = personaRuntimeDefaults(matchedPersona, devices, 'Gemini CLI');
    const cli = namedCli ?? defaults.cliRuntime;
    const model = namedCli
      ? matchedPersona?.defaultCliRuntime === namedCli
        ? matchedPersona.defaultModel
        : undefined
      : defaults.model;
    const effort = parseEffortFromText(lower) ?? defaults.effortLevel ?? 'high';
    // A matched persona's own skills come first, in persona order.
    const personaSkills = (matchedPersona?.recommendedSkillIds ?? []).flatMap((id) =>
      skills.filter((s) => s.id === id && s.enabled)
    );
    const matchedSkills =
      personaSkills.length > 0
        ? personaSkills
        : matchSkillsForText(`${newRole} ${text}`, skills, matchedPersona?.recommendedSkillIds ?? []);
    const palette = ['#E05A47', '#2563EB', '#0D9488', '#7C3AED', '#16A34A', '#D97706'];
    const newMember: TeamMember = {
      id: uid('mem'),
      name: newName,
      role: newRole,
      monogram: newName.slice(0, 2).toUpperCase(),
      accentHex: palette[(members.length + 1) % palette.length],
      personaId: matchedPersona?.id,
      skillIds: matchedSkills.map((s) => s.id),
      cliRuntime: cli,
      model: model || undefined,
      effortLevel: effort,
      autonomy: 'ask_risky',
    };

    const updatedTeams = teams.map((t) =>
      t.id === activeTeam?.id ? { ...t, members: [...t.members, newMember] } : t
    );

    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'workspace',
      intentTag: 'Team',
      timestamp: nowLabel(),
      text: `Added ${newMember.name} (${newMember.role}) to "${activeTeam?.name ?? 'Active Team'}" using ${cli} at ${effort} effort, equipped with the "${matchedPersona?.name ?? 'Default'}" persona and ${matchedSkills.map((s) => s.name).join(', ') || 'core skills'}.`,
    };

    return {
      board: {
        ...board,
        activities: [
          {
            id: uid('act'),
            actor: 'Orchestrator',
            action: `added ${newMember.name} (${newMember.role}) to team`,
            detail: `${cli} · ${effort} effort`,
            timestamp: nowLabel(),
            kind: 'system',
          },
          ...board.activities,
        ],
        chatMessages: [...board.chatMessages, operatorMsg, reply],
        updatedAt: nowLabel(),
      },
      updatedTeams,
      toast: { title: `${newMember.name} joined ${activeTeam?.name}`, detail: `${cli} · ${effort} effort`, tone: 'success' },
    };
  }

  // D. CHANGE MEMBER CLI AGENT OR EFFORT LEVEL (can also chain with adding a task!)
  const mentionedMember = members.find((m) => lower.includes(m.name.toLowerCase()));
  const requestedEffort = parseEffortFromText(lower);
  const requestedCli = parseCliFromText(lower);
  if (
    mentionedMember &&
    (requestedEffort || requestedCli) &&
    /\b(set|switch|change|use|upgrade|bump|effort|cli|model)\b/.test(lower)
  ) {
    const nextEffort = requestedEffort ?? mentionedMember.effortLevel;
    const nextCli = requestedCli ?? mentionedMember.cliRuntime;

    const updatedTeams = teams.map((t) =>
      t.id === activeTeam?.id
        ? {
            ...t,
            members: t.members.map((m) =>
              m.id === mentionedMember.id
                ? { ...m, effortLevel: nextEffort, cliRuntime: nextCli }
                : m
            ),
          }
        : t
    );

    let focusPodId: string | undefined;
    const updatedNodes = board.nodes.map((n) => {
      if (n.type === 'agent' && (n.memberId === mentionedMember.id || n.persona === mentionedMember.name)) {
        focusPodId = n.id;
        return {
          ...n,
          cliRuntime: nextCli,
          effortLevel: nextEffort,
          logs: [...n.logs.slice(-2), `Updated to ${nextCli} (--effort ${nextEffort})`],
          terminalLines: [
            ...(n.terminalLines ?? []).slice(-6),
            {
              id: uid('tl'),
              time: clockTime(),
              kind: 'ok' as const,
              text: `Orchestrator reconfigured runtime: ${nextCli} (--effort ${nextEffort})`,
            },
          ],
        };
      }
      return n;
    });

    const alsoWantsTask = /\b(add a? ?task|drill|check|audit|write|draft)\b/.test(lower);
    let nextBoard: Board = {
      ...board,
      nodes: updatedNodes,
      activities: [
        {
          id: uid('act'),
          actor: 'Orchestrator',
          action: `set ${mentionedMember.name} to ${nextCli} (${nextEffort} effort)`,
          detail: 'Updated team roster and active canvas pods',
          nodeId: focusPodId,
          timestamp: nowLabel(),
          kind: 'steer',
        },
        ...board.activities,
      ],
      updatedAt: nowLabel(),
    };

    if (alsoWantsTask) {
      // Also kick the pod or add a fresh checklist item directly onto their pod
      nextBoard = {
        ...nextBoard,
        nodes: nextBoard.nodes.map((n) => {
          if (n.id === focusPodId && n.type === 'agent') {
            return {
              ...n,
              status: 'running' as const,
              steps: [
                ...n.steps,
                { id: uid('st'), label: text.slice(0, 52), done: false },
              ],
            };
          }
          return n;
        }),
      };
    }

    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'workspace',
      goalId: contextGoal?.id,
      goalTitle: contextGoal?.title,
      intentTag: 'Control',
      timestamp: nowLabel(),
      text: `Updated ${mentionedMember.name} (${mentionedMember.role}) to ${nextCli} at ${nextEffort} effort across both the team definition and live canvas pod.${alsoWantsTask ? ' I also queued your requested follow-up work right onto their checklist.' : ''}`,
      actions: focusPodId ? [{ label: `${mentionedMember.name} Pod`, nodeId: focusPodId }] : undefined,
    };

    return {
      board: {
        ...nextBoard,
        chatMessages: [...board.chatMessages, operatorMsg, reply],
      },
      updatedTeams,
      focusNodeId: focusPodId,
      toast: { title: `${mentionedMember.name} updated`, detail: `${nextCli} · ${nextEffort} effort`, tone: 'success' },
    };
  }

  // E. MOUNT / UNMOUNT DEVICE FOLDERS VIA CHAT
  if (/\b(mount|unmount|connect folder|disconnect folder|attach folder)\b/.test(lower)) {
    const isUnmount = /\b(unmount|disconnect|remove folder)\b/.test(lower);
    let matchedDev: ClientDevice | undefined;
    let matchedDir: ClientDevice['directories'][number] | undefined;

    for (const dev of devices) {
      for (const dir of dev.directories) {
        if (
          lower.includes(dir.repoName.toLowerCase()) ||
          lower.includes(dir.path.toLowerCase()) ||
          dir.repoName
            .toLowerCase()
            .split('-')
            .some((part) => part.length > 3 && lower.includes(part))
        ) {
          matchedDev = dev;
          matchedDir = dir;
          break;
        }
      }
      if (matchedDir) break;
    }

    if (matchedDev && matchedDir) {
      const current = board.mountedDirectories ?? [];
      const exists = current.some(
        (m) => m.deviceId === matchedDev!.id && m.directoryId === matchedDir!.id
      );
      const nextMounted = isUnmount
        ? current.filter(
            (m) => !(m.deviceId === matchedDev!.id && m.directoryId === matchedDir!.id)
          )
        : exists
          ? current
          : [...current, { deviceId: matchedDev.id, directoryId: matchedDir.id }];

      const reply: ChatMessage = {
        id: uid('chat'),
        sender: 'orchestrator',
        category: 'workspace',
        intentTag: 'Device',
        timestamp: nowLabel(),
        text: isUnmount
          ? `Unmounted ${matchedDir.path} (${matchedDev.name}) from this workspace.`
          : `Mounted ${matchedDir.path} from ${matchedDev.name} into this workspace. Team members can now read and edit files there directly.`,
      };

      return {
        board: {
          ...board,
          mountedDirectories: nextMounted,
          activities: [
            {
              id: uid('act'),
              actor: 'Orchestrator',
              action: `${isUnmount ? 'unmounted' : 'mounted'} ${matchedDir.repoName}`,
              detail: `${matchedDev.name} · ${matchedDir.path}`,
              timestamp: nowLabel(),
              kind: 'system',
            },
            ...board.activities,
          ],
          chatMessages: [...board.chatMessages, operatorMsg, reply],
          updatedAt: nowLabel(),
        },
        toast: {
          title: isUnmount ? 'Folder unmounted' : 'Folder mounted',
          detail: `${matchedDev.name} · ${matchedDir.repoName}`,
          tone: 'success',
        },
      };
    }
  }

  // F. CREATE SPATIAL FRAME / STICKY NOTE / PIN MEMORY / AUTO-TIDY
  if (/\b(create a? ?frame|add a? ?frame|new frame|create a? ?zone)\b/.test(lower)) {
    const titleMatch = text.match(/(?:called|named|titled)\s+["']?([^"'\n]+?)["']?(?=\s+and\s+|$)/i);
    const frameTitle = titleMatch?.[1]?.trim() || 'New Workspace Zone';
    const maxRight =
      board.nodes.length > 0 ? Math.max(...board.nodes.map((n) => n.x + n.width)) : 60;
    const phaseNum = String(board.nodes.filter((n) => n.type === 'frame').length + 1).padStart(2, '0');
    const frameId = uid('frame');
    const newFrame: FrameNode = {
      id: frameId,
      type: 'frame',
      title: frameTitle,
      phaseLabel: phaseNum,
      tone: 'amber',
      createdBy: 'orchestrator',
      x: maxRight + 64,
      y: 60,
      width: 440,
      height: 520,
      zIndex: 1,
    };

    let nextBoard: Board = {
      ...board,
      nodes: [...board.nodes, newFrame],
      activities: [
        {
          id: uid('act'),
          actor: 'Orchestrator',
          action: `created frame "${frameTitle}"`,
          detail: wantsTidy ? 'Added spatial frame and tidied board layout.' : 'Placed new spatial zone on canvas.',
          nodeId: frameId,
          timestamp: nowLabel(),
          kind: 'system',
        },
        ...board.activities,
      ],
      updatedAt: nowLabel(),
    };
    if (wantsTidy) nextBoard = autoTidyBoard(nextBoard);

    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'workspace',
      intentTag: 'Workspace',
      timestamp: nowLabel(),
      text: `Created spatial frame "${frameTitle}" (Phase ${phaseNum}) on the canvas.${wantsTidy ? ' I also auto-tidied the board so all zones align cleanly.' : ''}`,
      actions: [{ label: frameTitle, nodeId: frameId }],
    };

    return {
      board: {
        ...nextBoard,
        chatMessages: [...board.chatMessages, operatorMsg, reply],
      },
      focusNodeId: frameId,
      toast: { title: 'Frame created', detail: frameTitle, tone: 'success' },
    };
  }

  if (/\b(add a? ?sticky|create a? ?sticky|sticky note)\b/.test(lower)) {
    const noteText =
      text.replace(/^(please\s+)?(add|create)\s+a?\s*sticky(\s+note)?\s*:?\s*/i, '').trim() ||
      'Operator reminder';
    const stickyId = uid('sticky');
    const newSticky: StickyNode = {
      id: stickyId,
      type: 'sticky',
      color: 'butter',
      text: noteText,
      author: 'Orchestrator',
      x: 140,
      y: 720,
      width: 230,
      height: 132,
      zIndex: 20,
    };
    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'standalone',
      intentTag: 'Workspace',
      timestamp: nowLabel(),
      text: `Placed a sticky note on the canvas: "${noteText}".`,
      actions: [{ label: 'Sticky Note', nodeId: stickyId }],
    };
    return {
      board: {
        ...board,
        nodes: [...board.nodes, newSticky],
        chatMessages: [...board.chatMessages, { ...operatorMsg, category: 'standalone', goalId: undefined, goalTitle: undefined }, reply],
        updatedAt: nowLabel(),
      },
      focusNodeId: stickyId,
    };
  }

  if (wantsTidy) {
    const tidied = autoTidyBoard(board);
    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'workspace',
      intentTag: 'Workspace',
      timestamp: nowLabel(),
      text: 'Auto-tidied the entire canvas—all frames, agent pods, and revision cards are cleanly aligned.',
    };
    return {
      board: {
        ...tidied,
        chatMessages: [...board.chatMessages, { ...operatorMsg, category: 'workspace' }, reply],
      },
      toast: { title: 'Canvas tidied', tone: 'success' },
    };
  }

  // 1. STANDUP / STATUS / DEVICES QUERY
  if (
    /\b(standup|status|summary|blocking|blocker|progress|report|what'?s left|devices|machines|mounted|roster)\b/.test(
      lower
    )
  ) {
    const agents = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
    const diffs = board.nodes.filter((n): n is DiffNode => n.type === 'diff');
    const openInbox = board.inboxItems.filter((i) => i.status === 'open');
    const running = agents.filter((a) => a.status === 'running' || a.status === 'revising');
    const done = agents.filter((a) => a.status === 'done');
    const pendingDiffs = diffs.filter((d) => d.reviewStatus !== 'approved');
    const onlineDevs = devices.filter((d) => d.status !== 'offline');
    const mountedCount = board.mountedDirectories?.length ?? 0;

    const actions: ChatActionRef[] = [];
    if (openInbox[0]) actions.push({ label: `Blocker: ${openInbox[0].agentName}`, nodeId: openInbox[0].nodeId });
    if (pendingDiffs[0]) actions.push({ label: pendingDiffs[0].filePath.split('/').pop() || 'Draft', nodeId: pendingDiffs[0].id });
    if (running[0]) actions.push({ label: `Active: ${running[0].persona}`, nodeId: running[0].id });

    const rosterSummary = members
      .map((m) => `${m.name} (${m.cliRuntime}/${m.effortLevel})`)
      .join(', ');

    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      intentTag: 'Standup',
      timestamp: nowLabel(),
      text: `${activeTeam?.name ?? 'Team'} [${rosterSummary}] across ${onlineDevs.length} online devices (${mountedCount} mounted folders): ${done.length}/${agents.length} pods done, ${running.length} active, ${pendingDiffs.length} draft${pendingDiffs.length === 1 ? '' : 's'} pending review. ${
        openInbox.length > 0
          ? `Open Needs You items: ${openInbox.map((i) => i.title).slice(0, 2).join('; ')}.`
          : 'No open blockers—pipeline is clear.'
      }`,
      actions,
    };

    return {
      board: {
        ...board,
        chatMessages: [...board.chatMessages, operatorMsg, reply],
      },
    };
  }

  // 2. PAUSE / RESUME CONTROL
  if (/\b(pause|stop all|halt|resume|unpause|start all|continue)\b/.test(lower)) {
    const isPause = /\b(pause|stop all|halt)\b/.test(lower);
    const mentionedAgent = board.nodes.find(
      (n): n is AgentNode =>
        n.type === 'agent' && lower.includes(n.persona.toLowerCase())
    );

    const nextNodes = board.nodes.map((n) => {
      if (n.type !== 'agent') return n;
      if (mentionedAgent && n.id !== mentionedAgent.id) return n;
      if (isPause && (n.status === 'running' || n.status === 'revising')) {
        return {
          ...n,
          status: 'paused' as const,
          logs: [...n.logs.slice(-3), 'Paused by Orchestrator on Operator command'],
        };
      }
      if (!isPause && (n.status === 'paused' || n.status === 'queued')) {
        return {
          ...n,
          status: 'running' as const,
          logs: [...n.logs.slice(-3), 'Resumed by Orchestrator'],
        };
      }
      return n;
    });

    const targetLabel = mentionedAgent ? mentionedAgent.persona : 'all active pods';
    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'workspace',
      goalId: contextGoal?.id,
      goalTitle: contextGoal?.title,
      intentTag: 'Control',
      timestamp: nowLabel(),
      text: isPause
        ? `Paused ${targetLabel}. No further edits or runs will execute until you tell me to resume.`
        : `Resumed ${targetLabel} and re-engaged the live workspace pipeline.`,
      actions: mentionedAgent ? [{ label: mentionedAgent.persona, nodeId: mentionedAgent.id }] : undefined,
    };

    return {
      board: {
        ...board,
        simulationRunning: !isPause,
        nodes: nextNodes,
        chatMessages: [...board.chatMessages, operatorMsg, reply],
      },
      focusNodeId: mentionedAgent?.id,
    };
  }

  // 3. CREATE NEW GOAL & FULL GRAPH DECOMPOSITION
  if (
    /\b(create a goal|new goal|launch goal|start a goal|build a new|draft a new|plan a new|implement a new)\b/.test(
      lower
    ) ||
    board.nodes.filter((n) => n.type === 'agent').length === 0
  ) {
    const cleanTitle = text
      .replace(/^(please\s+)?(create a goal to|new goal:?|launch goal:?|start a goal to|draft a new|plan a new|build|implement)\s+/i, '')
      .trim();
    const title =
      cleanTitle.charAt(0).toUpperCase() + cleanTitle.slice(1, 56) + (cleanTitle.length > 56 ? '…' : '');
    const slug =
      cleanTitle
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-|-$/g, '')
        .slice(0, 24) || 'new-goal';

    const maxBottom =
      board.nodes.length > 0 ? Math.max(...board.nodes.map((n) => n.y + n.height)) : 60;
    const goalId = uid('goal');
    const goalNode: GoalNode = {
      id: goalId,
      type: 'goal',
      title: title || 'New Orchestrated Goal',
      prompt: text,
      status: 'draft',
      spawnedTaskIds: [],
      targetBranch: `workstream/${slug}`,
      x: 96,
      y: board.nodes.length <= 2 ? 120 : maxBottom + 76,
      width: 356,
      height: 245,
      zIndex: 12,
    };

    const withGoal: Board = {
      ...board,
      nodes: [...board.nodes, goalNode],
    };

    const result = decomposeGoalOnBoard(
      withGoal,
      goalId,
      text,
      title,
      teams,
      personas,
      skills,
      devices
    );

    const taggedOperator: ChatMessage = {
      ...operatorMsg,
      category: 'goal',
      goalId,
      goalTitle: title || 'New Orchestrated Goal',
    };
    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: 'goal',
      goalId,
      goalTitle: title || 'New Orchestrated Goal',
      intentTag: 'Goal',
      timestamp: nowLabel(),
      text: `Created goal "${title}" and dispatched 3 wired pods from ${activeTeam?.name ?? 'your team'} across your mounted folders with an initial draft artifact.`,
      actions: [
        { label: 'Goal Card', nodeId: goalId },
        { label: 'Lead Pod', nodeId: result.spawnedIds[0] },
        { label: 'Initial Draft', nodeId: result.diffId },
      ],
    };

    return {
      board: {
        ...result.board,
        chatMessages: [...board.chatMessages, taggedOperator, reply],
      },
      focusNodeId: goalId,
    };
  }

  // 4. ADD A SINGLE TASK FOR A TEAM MEMBER
  if (/\b(add a? ?task|assign|have \w+ (write|draft|add|test|audit|check|drill|build|research)|spin up|create a task)\b/.test(lower)) {
    const chosenMember = pickMemberForIntent(text, members, skills);
    const matchedSkills = matchSkillsForText(text, skills, chosenMember?.skillIds ?? []);
    const personaName = personas.find((p) => p.id === chosenMember?.personaId)?.name;
    const taskTitle = text
      .replace(/^(please\s+)?(add a? ?task( to| for)?|create a task( to| for)?|spin up a? ?pod( to| for)?)\s*/i, '')
      .trim();
    const formattedTitle =
      taskTitle.charAt(0).toUpperCase() + taskTitle.slice(1, 48) + (taskTitle.length > 48 ? '…' : '');

    const implFrame =
      board.nodes.find((n): n is FrameNode => n.type === 'frame' && n.phaseLabel === '02') ??
      board.nodes.find((n): n is FrameNode => n.type === 'frame');

    const existingAgents = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
    const newAgentId = uid('agent');

    let x = 564;
    let y = 140;
    let updatedNodes = [...board.nodes];

    if (implFrame) {
      const inside = board.nodes.filter((n) => isNodeInsideFrame(n, implFrame));
      const lowestBottom =
        inside.length > 0
          ? Math.max(...inside.map((n) => n.y + n.height))
          : implFrame.y + 68;
      x = implFrame.x + 34;
      y = lowestBottom + 24;
      const neededHeight = y + 248 - implFrame.y + 28;
      if (neededHeight > implFrame.height) {
        updatedNodes = updatedNodes.map((n) =>
          n.id === implFrame.id ? { ...n, height: neededHeight } : n
        );
      }
    } else if (existingAgents.length > 0) {
      const last = existingAgents[existingAgents.length - 1];
      x = last.x;
      y = last.y + last.height + 28;
    }

    const skillSteps = matchedSkills[0]?.checklistSteps?.slice(0, 3) ?? [
      'Inspect mounted files & Shared Memory',
      `Execute: ${formattedTitle}`,
      'Stage output for downstream verification',
    ];

    const deviceTarget = resolveDeviceTarget(board, chosenMember, devices, text);
    const effort = parseEffortFromText(lower) ?? chosenMember?.effortLevel ?? 'high';
    const cli = parseCliFromText(lower) ?? deviceTarget.cliRuntime;

    const newAgent: AgentNode = {
      id: newAgentId,
      type: 'agent',
      memberId: chosenMember?.id,
      personaId: chosenMember?.personaId,
      personaName,
      persona: chosenMember?.name ?? 'Team Agent',
      roleLabel: chosenMember?.role ?? 'Specialist',
      monogram: chosenMember?.monogram ?? 'AG',
      accentHex: chosenMember?.accentHex ?? '#E05A47',
      cliRuntime: cli,
      effortLevel: effort,
      deviceId: deviceTarget.deviceId,
      deviceName: deviceTarget.deviceName,
      workingDir: deviceTarget.workingDir,
      equippedSkillIds: chosenMember?.skillIds.length ? chosenMember.skillIds : matchedSkills.map((s) => s.id),
      title: formattedTitle || 'Mid-Flight Task',
      summary: `Dispatched to ${deviceTarget.deviceName} (${deviceTarget.workingDir}) via ${cli} (--effort ${effort}).`,
      status: 'running',
      elapsedSeconds: 2,
      filesTouched: 1,
      steps: skillSteps.map((label, idx) => ({ id: uid('st'), label, done: idx === 0 })),
      logs: [
        `Connected to ${deviceTarget.deviceName} · ${cli} (--effort ${effort})`,
        `Working dir: ${deviceTarget.workingDir}`,
      ],
      terminalLines: [
        {
          id: uid('tl'),
          time: clockTime(),
          kind: 'cmd',
          text: `[${deviceTarget.deviceName}] $ ${cliCommandPrefix(cli)} --effort ${effort} --dir ${deviceTarget.workingDir}`,
        },
        {
          id: uid('tl'),
          time: clockTime(),
          kind: 'info',
          text: `Persona: ${personaName ?? 'Custom'} · Skill: ${matchedSkills[0]?.name ?? 'Core'}`,
        },
      ],
      x,
      y,
      width: 372,
      height: 248,
      zIndex: 14,
    };

    const newEdges: CanvasEdge[] = [];
    const activeGoal = board.nodes.find((n) => n.type === 'goal');
    if (activeGoal) {
      newEdges.push({
        id: uid('edge'),
        sourceId: activeGoal.id,
        targetId: newAgentId,
        kind: 'dependency',
        label: 'Added',
      });
    }

    const reply: ChatMessage = {
      id: uid('chat'),
      sender: 'orchestrator',
      category: contextGoal ? 'goal' : 'standalone',
      goalId: contextGoal?.id,
      goalTitle: contextGoal?.title,
      intentTag: 'Task',
      timestamp: nowLabel(),
      text: `Assigned "${formattedTitle}" to ${newAgent.persona} (${newAgent.roleLabel}) running ${cli} at ${effort} effort on ${deviceTarget.deviceName} (${deviceTarget.workingDir}). Dependencies wired automatically.`,
      actions: [{ label: `${newAgent.persona} Pod`, nodeId: newAgentId }],
    };

    return {
      board: {
        ...board,
        nodes: [...updatedNodes, newAgent],
        edges: [...board.edges, ...newEdges],
        activities: [
          {
            id: uid('act'),
            actor: 'Orchestrator',
            action: `assigned task to ${newAgent.persona}`,
            detail: `${formattedTitle} · ${cli} (${effort})`,
            nodeId: newAgentId,
            timestamp: nowLabel(),
            kind: 'steer',
          },
          ...board.activities,
        ],
        chatMessages: [...board.chatMessages, operatorMsg, reply],
        updatedAt: nowLabel(),
      },
      focusNodeId: newAgentId,
    };
  }

  // 5. DEFAULT: MID-FLIGHT STEERING / REQUIREMENT PIVOT
  const targetMember = pickMemberForIntent(text, members, skills);
  const agents = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
  const steeredAgents = agents.filter(
    (a) =>
      lower.includes(a.persona.toLowerCase()) ||
      a.persona === targetMember?.name ||
      a.status === 'running'
  );
  const targetAgentIds = new Set(
    (steeredAgents.length > 0 ? steeredAgents : agents.slice(0, 2)).map((a) => a.id)
  );

  const memoryEntry: MemoryEntry = {
    id: uid('mem'),
    category: 'Decision',
    text: `Mid-flight steering: ${text}`,
    source: 'Orchestrator (Operator)',
    updatedAt: nowLabel(),
  };

  let memoryNodeId: string | undefined;
  let updatedNodes: CanvasNode[] = board.nodes.map((node) => {
    if (node.type === 'memory') {
      memoryNodeId = node.id;
      return {
        ...node,
        entries: [memoryEntry, ...node.entries],
      };
    }

    if (node.type === 'agent' && targetAgentIds.has(node.id)) {
      const shortDirective = text.slice(0, 46) + (text.length > 46 ? '…' : '');
      return {
        ...node,
        status: node.status === 'needs_you' ? 'needs_you' : ('revising' as const),
        steps: [
          ...node.steps,
          { id: uid('st'), label: `Apply steering: ${shortDirective}`, done: false },
        ],
        logs: [...node.logs.slice(-2), `Orchestrator steered: ${shortDirective}`],
        terminalLines: [
          ...(node.terminalLines ?? []).slice(-6),
          {
            id: uid('tl'),
            time: clockTime(),
            kind: 'warn' as const,
            text: `Mid-flight directive: "${shortDirective}"`,
          },
          {
            id: uid('tl'),
            time: clockTime(),
            kind: 'patch' as const,
            text: 'Re-aligning work with updated Shared Team Memory...',
          },
        ],
      };
    }

    return node;
  });

  if (!memoryNodeId) {
    memoryNodeId = uid('memory');
    const newMem: MemoryNode = {
      id: memoryNodeId,
      type: 'memory',
      title: 'Shared Team Memory',
      x: 96,
      y: 410,
      width: 356,
      height: 250,
      zIndex: 10,
      entries: [memoryEntry],
    };
    updatedNodes = [...updatedNodes, newMem];
  }

  const steeredList = updatedNodes.filter(
    (n): n is AgentNode => n.type === 'agent' && targetAgentIds.has(n.id)
  );

  const actions: ChatActionRef[] = [
    ...(memoryNodeId ? [{ label: 'Updated Memory', nodeId: memoryNodeId }] : []),
    ...steeredList.slice(0, 2).map((a) => ({ label: `Steered: ${a.persona}`, nodeId: a.id })),
  ];

  const reply: ChatMessage = {
    id: uid('chat'),
    sender: 'orchestrator',
    category: contextGoal ? 'goal' : 'standalone',
    goalId: contextGoal?.id,
    goalTitle: contextGoal?.title,
    intentTag: 'Steering',
    timestamp: nowLabel(),
    text: `Picked up your direction. I pinned this into Shared Team Memory and steered ${
      steeredList.length > 0
        ? steeredList.map((a) => a.persona).join(' and ')
        : 'your active team'
    } into revising mode with updated checklists.`,
    actions,
  };

  return {
    board: {
      ...board,
      nodes: updatedNodes,
      activities: [
        {
          id: uid('act'),
          actor: 'Orchestrator',
          action: `steered ${steeredList.map((a) => a.persona).join(', ') || 'team'} mid-flight`,
          detail: text,
          nodeId: steeredList[0]?.id ?? memoryNodeId,
          timestamp: nowLabel(),
          kind: 'steer',
        },
        ...board.activities,
      ],
      chatMessages: [...board.chatMessages, operatorMsg, reply],
      updatedAt: nowLabel(),
    },
    focusNodeId: steeredList[0]?.id ?? memoryNodeId,
  };
}

/**
 * Advances running/revising agents with realistic step completion + live
 * terminal traces and unlocks downstream Orchestrator-wired pods automatically.
 */
export function stepBoardSimulation(board: Board): Board {
  if (!board.simulationRunning) return board;

  let changed = false;
  const newActivities: ActivityItem[] = [];
  const updatedNodes = board.nodes.map((node) => {
    if (node.type !== 'agent') return node;

    if (node.status === 'running' || node.status === 'revising') {
      changed = true;
      const nextElapsed = node.elapsedSeconds + 3;
      const nextIncompleteIdx = node.steps.findIndex((s) => !s.done);

      if (nextIncompleteIdx !== -1 && nextElapsed % 6 < 3) {
        const nextSteps = node.steps.map((s, idx) =>
          idx === nextIncompleteIdx ? { ...s, done: true } : s
        );
        const completedStep = node.steps[nextIncompleteIdx];
        const allDone = nextSteps.every((s) => s.done);
        const nextTerminal: TerminalLine[] = [
          ...(node.terminalLines ?? []).slice(-10),
          {
            id: uid('tl'),
            time: clockTime(),
            kind: allDone ? 'ok' : 'patch',
            text: allDone
              ? `Verified & completed: ${completedStep.label}`
              : `Completed step: ${completedStep.label}`,
          },
        ];

        if (allDone) {
          newActivities.push({
            id: uid('act'),
            actor: node.persona,
            action:
              node.status === 'revising'
                ? 'completed steered revision'
                : 'finished task execution',
            detail: `${node.title} — all ${nextSteps.length} steps verified.`,
            nodeId: node.id,
            timestamp: nowLabel(),
            kind: 'handoff',
          });
          return {
            ...node,
            status: 'done' as const,
            elapsedSeconds: nextElapsed,
            steps: nextSteps,
            logs: [
              ...node.logs.slice(-3),
              `Completed: ${completedStep.label}`,
              'All steps verified — ready for Orchestrator handoff.',
            ],
            terminalLines: nextTerminal,
          };
        }

        return {
          ...node,
          elapsedSeconds: nextElapsed,
          steps: nextSteps,
          logs: [...node.logs.slice(-3), `Done: ${completedStep.label}`],
          terminalLines: nextTerminal,
        };
      }

      return {
        ...node,
        elapsedSeconds: nextElapsed,
      };
    }

    return node;
  });

  const nodeMap = new Map(updatedNodes.map((n) => [n.id, n]));
  const finalNodes = updatedNodes.map((node) => {
    if (node.type !== 'agent' || node.status !== 'queued') return node;

    const incomingDeps = board.edges.filter(
      (e) => e.targetId === node.id && e.kind === 'dependency'
    );
    if (incomingDeps.length === 0) return node;

    const allReady = incomingDeps.every((edge) => {
      const src = nodeMap.get(edge.sourceId);
      if (!src) return true;
      if (src.type === 'agent') return src.status === 'done' || src.status === 'approved';
      if (src.type === 'diff') return src.reviewStatus === 'approved';
      if (src.type === 'goal')
        return src.status === 'orchestrating' || src.status === 'complete';
      return true;
    });

    if (allReady) {
      changed = true;
      newActivities.push({
        id: uid('act'),
        actor: node.persona,
        action: 'started via Orchestrator handoff',
        detail: node.title,
        nodeId: node.id,
        timestamp: nowLabel(),
        kind: 'handoff',
      });
      return {
        ...node,
        status: 'running' as const,
        logs: [...node.logs.slice(-2), 'Upstream gates cleared — starting execution...'],
        terminalLines: [
          ...(node.terminalLines ?? []).slice(-10),
          {
            id: uid('tl'),
            time: clockTime(),
            kind: 'cmd' as const,
            text: `[${node.deviceName || 'Runner'}] $ ${cliCommandPrefix(node.cliRuntime || 'Gemini CLI')} --effort ${node.effortLevel || 'medium'} --upstream-gates=verified`,
          },
        ],
      };
    }

    return node;
  });

  const finalMap = new Map(finalNodes.map((n) => [n.id, n]));
  const withUpdatedGoals = finalNodes.map((node) => {
    if (
      node.type !== 'goal' ||
      node.status !== 'orchestrating' ||
      node.spawnedTaskIds.length === 0
    ) {
      return node;
    }
    const allSpawnedDone = node.spawnedTaskIds.every((id) => {
      const child = finalMap.get(id);
      return child && child.type === 'agent' && child.status === 'done';
    });
    if (allSpawnedDone) {
      changed = true;
      return { ...node, status: 'complete' as const };
    }
    return node;
  });

  if (!changed) return board;

  return {
    ...board,
    nodes: withUpdatedGoals,
    activities: [...newActivities, ...board.activities].slice(0, 50),
  };
}

export function autoTidyBoard(board: Board): Board {
  const frames = board.nodes
    .filter((n): n is FrameNode => n.type === 'frame')
    .sort((a, b) => a.x - b.x || a.y - b.y);

  const assignedIds = new Set<string>();
  const nextNodes = new Map<string, CanvasNode>(board.nodes.map((n) => [n.id, { ...n }]));

  let cursorX = 60;
  const topY = 60;
  const frameGap = 60;
  const padX = 32;
  const headerPad = 68;
  const childGap = 26;

  for (const frame of frames) {
    const children = board.nodes
      .filter((n) => !assignedIds.has(n.id) && isNodeInsideFrame(n, frame))
      .sort((a, b) => a.y - b.y || a.x - b.x);

    children.forEach((c) => assignedIds.add(c.id));

    const maxChildWidth =
      children.length > 0 ? Math.max(...children.map((c) => c.width)) : 360;
    const frameWidth = Math.max(410, maxChildWidth + padX * 2);

    let childY = topY + headerPad;
    for (const child of children) {
      nextNodes.set(child.id, {
        ...child,
        x: cursorX + padX,
        y: childY,
      });
      childY += child.height + childGap;
    }

    const frameHeight = Math.max(460, childY - topY + 14);
    nextNodes.set(frame.id, {
      ...frame,
      x: cursorX,
      y: topY,
      width: frameWidth,
      height: frameHeight,
    });

    cursorX += frameWidth + frameGap;
  }

  const looseNodes = board.nodes
    .filter((n) => n.type !== 'frame' && !assignedIds.has(n.id))
    .sort((a, b) => a.x - b.x || a.y - b.y);

  if (looseNodes.length > 0) {
    const maxFrameBottom =
      frames.length > 0
        ? Math.max(
            ...frames.map((f) => {
              const updated = nextNodes.get(f.id)!;
              return updated.y + updated.height;
            })
          )
        : 40;

    let looseX = 60;
    const looseY = frames.length > 0 ? maxFrameBottom + 44 : 100;
    for (const node of looseNodes) {
      nextNodes.set(node.id, {
        ...node,
        x: looseX,
        y: looseY,
      });
      looseX += node.width + 28;
    }
  }

  return {
    ...board,
    nodes: board.nodes.map((n) => nextNodes.get(n.id) ?? n),
    updatedAt: nowLabel(),
  };
}
