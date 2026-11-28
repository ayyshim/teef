import type {
  AgentNode,
  Board,
  CanvasEdge,
  CanvasNode,
  DiffNode,
  FrameNode,
  GoalNode,
  NodeType,
  ViewportState,
} from '../../types/board';

export interface TidyViewport {
  /** Visible canvas width in CSS pixels */
  width: number;
  /** Visible canvas height in CSS pixels */
  height: number;
  /** Current camera zoom factor (defaults to 1) */
  zoom?: number;
}

export interface NodeSize {
  width: number;
  height: number;
}

export interface NodeBox {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface LayoutSpacing {
  originX: number;
  originY: number;
  framePadX: number;
  frameHeaderPad: number;
  framePadBottom: number;
  columnGap: number;
  rowGap: number;
  diffDockGap: number;
  diffStackGap: number;
  goalGapX: number;
  goalGapY: number;
  sectionGap: number;
  standaloneGapX: number;
  standaloneGapY: number;
}

export interface LayoutOptions {
  /** Edges used to resolve dependency columns and diff ownership */
  edges?: readonly CanvasEdge[];
  /** Optional real measured node sizes keyed by node ID */
  measuredSizes?: ReadonlyMap<string, NodeSize> | Readonly<Record<string, NodeSize>>;
  /** Optional spacing overrides */
  spacing?: Partial<LayoutSpacing>;
}

export interface GoalGroupSummary {
  goalId: string;
  frameId: string | null;
  bounds: NodeBox;
  podColumns: string[][];
  dockedDiffIds: string[];
}

export interface LayoutBounds {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
  width: number;
  height: number;
}

export interface LayoutResult {
  /** Computed world-space box for every input node ID */
  positions: Record<string, NodeBox>;
  /** Responsive goal-frame column count derived from viewport width and zoom */
  goalColumns: number;
  /** Bounding box of all laid-out nodes */
  bounds: LayoutBounds;
  /** Recommended camera viewport that fits the entire laid-out board */
  fitViewport: ViewportState;
  /** Per-goal layout summaries (including virtual bounds when a goal has no frame) */
  goalGroups: GoalGroupSummary[];
}

export const DEFAULT_SPACING: LayoutSpacing = {
  originX: 60,
  originY: 60,
  framePadX: 32,
  frameHeaderPad: 68,
  framePadBottom: 32,
  columnGap: 56,
  rowGap: 28,
  diffDockGap: 24,
  diffStackGap: 16,
  goalGapX: 72,
  goalGapY: 72,
  sectionGap: 88,
  standaloneGapX: 32,
  standaloneGapY: 32,
};

const DEFAULT_NODE_SIZES: Record<NodeType, NodeSize> = {
  frame: { width: 440, height: 480 },
  goal: { width: 356, height: 245 },
  agent: { width: 372, height: 256 },
  diff: { width: 392, height: 326 },
  memory: { width: 356, height: 248 },
  sticky: { width: 240, height: 132 },
  attachment: { width: 248, height: 136 },
  media: { width: 360, height: 280 },
};

const MIN_NODE_SIZES: Record<NodeType, NodeSize> = {
  frame: { width: 320, height: 220 },
  goal: { width: 280, height: 180 },
  agent: { width: 280, height: 140 },
  diff: { width: 300, height: 200 },
  memory: { width: 260, height: 180 },
  sticky: { width: 160, height: 100 },
  attachment: { width: 180, height: 100 },
  media: { width: 160, height: 120 },
};

type AgentWithOptionalDeps = AgentNode & { dependsOn?: readonly string[] };

function compareIds(a: string, b: string): number {
  if (a === b) return 0;
  return a < b ? -1 : 1;
}

function clampZoom(zoom?: number): number {
  if (typeof zoom !== 'number' || !Number.isFinite(zoom) || zoom <= 0) {
    return 1;
  }
  return Math.min(2.5, Math.max(0.25, zoom));
}

function roundPx(value: number): number {
  return Math.round(value);
}

function lookupMeasuredSize(
  id: string,
  measuredSizes?: ReadonlyMap<string, NodeSize> | Readonly<Record<string, NodeSize>>
): NodeSize | undefined {
  if (!measuredSizes) return undefined;
  if (measuredSizes instanceof Map) {
    return measuredSizes.get(id);
  }
  return (measuredSizes as Readonly<Record<string, NodeSize>>)[id];
}

export function resolveNodeSize(
  node: CanvasNode,
  measuredSizes?: ReadonlyMap<string, NodeSize> | Readonly<Record<string, NodeSize>>
): NodeSize {
  const min = MIN_NODE_SIZES[node.type];
  const fallback = DEFAULT_NODE_SIZES[node.type];
  const measured = lookupMeasuredSize(node.id, measuredSizes);

  const rawW =
    measured && Number.isFinite(measured.width) && measured.width > 0
      ? measured.width
      : Number.isFinite(node.width) && node.width > 0
        ? node.width
        : fallback.width;

  const rawH =
    measured && Number.isFinite(measured.height) && measured.height > 0
      ? measured.height
      : Number.isFinite(node.height) && node.height > 0
        ? node.height
        : fallback.height;

  return {
    width: roundPx(Math.max(min.width, rawW)),
    height: roundPx(Math.max(min.height, rawH)),
  };
}

function isInsideFrame(node: CanvasNode, frame: FrameNode): boolean {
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

interface PodUnitLayout {
  podId: string;
  diffIds: string[];
  width: number;
  height: number;
  /** Local positions relative to unit top-left (0, 0) */
  localBoxes: Map<string, NodeBox>;
}

function buildPodUnit(
  pod: AgentNode,
  diffs: readonly DiffNode[],
  sizeMap: ReadonlyMap<string, NodeSize>,
  spacing: LayoutSpacing
): PodUnitLayout {
  const podSize = sizeMap.get(pod.id)!;
  const localBoxes = new Map<string, NodeBox>();
  localBoxes.set(pod.id, {
    x: 0,
    y: 0,
    width: podSize.width,
    height: podSize.height,
  });

  if (diffs.length === 0) {
    return {
      podId: pod.id,
      diffIds: [],
      width: podSize.width,
      height: podSize.height,
      localBoxes,
    };
  }

  const sortedDiffs = [...diffs].sort(
    (a, b) => compareIds(a.filePath || '', b.filePath || '') || compareIds(a.id, b.id)
  );

  const dockX = podSize.width + spacing.diffDockGap;
  let diffY = 0;
  let maxDiffW = 0;

  for (const diff of sortedDiffs) {
    const dSize = sizeMap.get(diff.id)!;
    localBoxes.set(diff.id, {
      x: dockX,
      y: diffY,
      width: dSize.width,
      height: dSize.height,
    });
    maxDiffW = Math.max(maxDiffW, dSize.width);
    diffY += dSize.height + spacing.diffStackGap;
  }

  const totalDiffH = diffY - spacing.diffStackGap;
  return {
    podId: pod.id,
    diffIds: sortedDiffs.map((d) => d.id),
    width: dockX + maxDiffW,
    height: Math.max(podSize.height, totalDiffH),
    localBoxes,
  };
}

/**
 * Resolve which AgentNode owns each DiffNode.
 */
function resolveDiffOwners(
  agents: readonly AgentNode[],
  diffs: readonly DiffNode[],
  edges: readonly CanvasEdge[]
): Map<string, string> {
  const agentIds = new Set(agents.map((a) => a.id));
  const owners = new Map<string, string>();

  // 1. Explicit sourceAgentId
  for (const diff of diffs) {
    if (diff.sourceAgentId && agentIds.has(diff.sourceAgentId)) {
      owners.set(diff.id, diff.sourceAgentId);
    }
  }

  // 2. Incoming `produces` edges (sorted deterministically)
  const producesEdges = edges
    .filter((e) => e.kind === 'produces' && agentIds.has(e.sourceId))
    .sort((a, b) => compareIds(a.sourceId, b.sourceId) || compareIds(a.id, b.id));

  for (const edge of producesEdges) {
    if (!owners.has(edge.targetId)) {
      owners.set(edge.targetId, edge.sourceId);
    }
  }

  // 3. Unique persona fallback when authorAgent unambiguously matches a single pod
  const agentsByPersona = new Map<string, string[]>();
  for (const agent of agents) {
    const key = agent.persona.trim().toLowerCase();
    if (!key) continue;
    const list = agentsByPersona.get(key) ?? [];
    list.push(agent.id);
    agentsByPersona.set(key, list);
  }

  for (const diff of diffs) {
    if (owners.has(diff.id)) continue;
    const key = (diff.authorAgent || '').trim().toLowerCase();
    const matches = agentsByPersona.get(key);
    if (matches && matches.length === 1) {
      owners.set(diff.id, matches[0]);
    }
  }

  return owners;
}

/**
 * Compute dependency depth columns (0 = roots, 1 = dependents of roots, ...)
 * for a subset of AgentNodes using longest-path topological layering with
 * deterministic cycle breaking and barycenter ordering to minimize crossings.
 */
function computeDependencyColumns(
  pods: readonly AgentNode[],
  edges: readonly CanvasEdge[],
  diffOwners: ReadonlyMap<string, string>,
  preferredOrder?: readonly string[]
): { columns: AgentNode[][]; depths: Map<string, number> } {
  if (pods.length === 0) {
    return { columns: [], depths: new Map() };
  }

  const podMap = new Map(pods.map((p) => [p.id, p]));
  const podIds = new Set(podMap.keys());
  const preds = new Map<string, Set<string>>();
  const succs = new Map<string, Set<string>>();

  for (const pod of pods) {
    preds.set(pod.id, new Set());
    succs.set(pod.id, new Set());
  }

  const addDep = (fromId: string, toId: string) => {
    if (fromId === toId || !podIds.has(fromId) || !podIds.has(toId)) return;
    preds.get(toId)!.add(fromId);
    succs.get(fromId)!.add(toId);
  };

  // Edge-based dependencies (direct agent -> agent and diff-gate owner(diff) -> agent)
  for (const edge of edges) {
    if (edge.kind !== 'dependency') continue;
    if (podIds.has(edge.sourceId) && podIds.has(edge.targetId)) {
      addDep(edge.sourceId, edge.targetId);
    } else if (diffOwners.has(edge.sourceId) && podIds.has(edge.targetId)) {
      const ownerId = diffOwners.get(edge.sourceId)!;
      if (podIds.has(ownerId)) {
        addDep(ownerId, edge.targetId);
      }
    }
  }

  // Inline optional dependsOn support (by node id or case-insensitive persona/title)
  for (const pod of pods as readonly AgentWithOptionalDeps[]) {
    if (!Array.isArray(pod.dependsOn)) continue;
    for (const rawDep of pod.dependsOn) {
      const want = rawDep.trim().toLowerCase();
      if (!want) continue;
      if (podIds.has(rawDep)) {
        addDep(rawDep, pod.id);
        continue;
      }
      const match = [...pods]
        .sort((a, b) => compareIds(a.id, b.id))
        .find(
          (candidate) =>
            candidate.id !== pod.id &&
            (candidate.id.toLowerCase() === want ||
              candidate.persona.trim().toLowerCase() === want ||
              candidate.title.trim().toLowerCase() === want)
        );
      if (match) {
        addDep(match.id, pod.id);
      }
    }
  }

  // Kahn's topological layering with longest-path depth and deterministic cycle breaking
  const inDegree = new Map<string, number>();
  const depths = new Map<string, number>();
  const remaining = new Set<string>(podIds);

  for (const id of podIds) {
    inDegree.set(id, preds.get(id)!.size);
    depths.set(id, 0);
  }

  const orderIndex = new Map<string, number>();
  if (preferredOrder) {
    preferredOrder.forEach((id, idx) => {
      if (!orderIndex.has(id)) orderIndex.set(id, idx);
    });
  }

  const tieBreakPods = (aId: string, bId: string): number => {
    const aIdx = orderIndex.get(aId) ?? Number.MAX_SAFE_INTEGER;
    const bIdx = orderIndex.get(bId) ?? Number.MAX_SAFE_INTEGER;
    if (aIdx !== bIdx) return aIdx - bIdx;
    const aPod = podMap.get(aId)!;
    const bPod = podMap.get(bId)!;
    const personaCmp = compareIds(aPod.persona, bPod.persona);
    if (personaCmp !== 0) return personaCmp;
    return compareIds(aId, bId);
  };

  while (remaining.size > 0) {
    const ready = [...remaining]
      .filter((id) => (inDegree.get(id) ?? 0) === 0)
      .sort(tieBreakPods);

    let nextId: string;
    if (ready.length > 0) {
      nextId = ready[0];
    } else {
      // Deterministic cycle break: pick remaining node with fewest unsatisfied preds, then tieBreak
      const candidates = [...remaining].sort((a, b) => {
        const degDiff = (inDegree.get(a) ?? 0) - (inDegree.get(b) ?? 0);
        return degDiff !== 0 ? degDiff : tieBreakPods(a, b);
      });
      nextId = candidates[0];
    }

    remaining.delete(nextId);
    const curDepth = depths.get(nextId) ?? 0;

    for (const succId of succs.get(nextId)!) {
      if (!remaining.has(succId)) continue;
      depths.set(succId, Math.max(depths.get(succId) ?? 0, curDepth + 1));
      inDegree.set(succId, Math.max(0, (inDegree.get(succId) ?? 0) - 1));
    }
  }

  // Group into columns and order each column by upstream barycenter to minimize crossings
  const maxDepth = Math.max(0, ...depths.values());
  const columns: AgentNode[][] = Array.from({ length: maxDepth + 1 }, () => []);
  const rowIndexInCol = new Map<string, number>();

  for (let d = 0; d <= maxDepth; d++) {
    const idsAtDepth = [...podIds].filter((id) => depths.get(id) === d);
    idsAtDepth.sort((aId, bId) => {
      if (d > 0) {
        const bary = (id: string): number => {
          const upstreamRows: number[] = [];
          for (const pId of preds.get(id)!) {
            const row = rowIndexInCol.get(pId);
            if (row !== undefined) upstreamRows.push(row);
          }
          if (upstreamRows.length === 0) return Number.MAX_SAFE_INTEGER;
          return upstreamRows.reduce((s, r) => s + r, 0) / upstreamRows.length;
        };
        const diff = bary(aId) - bary(bId);
        if (Math.abs(diff) > 1e-6) return diff;
      }
      return tieBreakPods(aId, bId);
    });

    idsAtDepth.forEach((id, idx) => {
      rowIndexInCol.set(id, idx);
      columns[d].push(podMap.get(id)!);
    });
  }

  return { columns, depths };
}

/**
 * Derive how many goal frames fit side-by-side given viewport width and zoom.
 */
export function computeGoalColumns(
  goalWidths: readonly number[],
  viewport: TidyViewport,
  gapX: number = DEFAULT_SPACING.goalGapX
): number {
  if (goalWidths.length === 0) return 0;
  if (goalWidths.length === 1) return 1;

  const zoom = clampZoom(viewport.zoom);
  const safeWidth = Number.isFinite(viewport.width) && viewport.width > 0 ? viewport.width : 1280;
  const effectiveWorldWidth = Math.max(320, safeWidth) / zoom;
  const avgWidth = goalWidths.reduce((sum, w) => sum + w, 0) / goalWidths.length;
  const rawCols = Math.floor((effectiveWorldWidth + gapX) / Math.max(320, avgWidth + gapX));

  return Math.max(1, Math.min(goalWidths.length, rawCols));
}

/**
 * Compute a camera viewport that centers and fits the laid-out board cleanly.
 */
export function computeFitViewport(
  bounds: LayoutBounds,
  viewport: TidyViewport
): ViewportState {
  if (bounds.width <= 0 || bounds.height <= 0) {
    return { x: 80, y: 80, zoom: 0.9 };
  }

  const safeW = Number.isFinite(viewport.width) && viewport.width > 0 ? viewport.width : 1080;
  const safeH = Number.isFinite(viewport.height) && viewport.height > 0 ? viewport.height : 800;

  const padX = Math.min(120, Math.max(48, safeW * 0.08));
  const padY = Math.min(130, Math.max(56, safeH * 0.1));
  const topStripBias = safeW >= 768 ? 14 : 0;

  const availW = Math.max(120, safeW - padX);
  const availH = Math.max(120, safeH - padY);

  const rawZoom = Math.min(availW / bounds.width, availH / bounds.height);
  const zoom = Math.round(Math.min(1.05, Math.max(0.28, rawZoom)) * 1000) / 1000;

  const centerX = (bounds.minX + bounds.maxX) / 2;
  const centerY = (bounds.minY + bounds.maxY) / 2;

  return {
    zoom,
    x: roundPx(safeW / 2 - centerX * zoom),
    y: roundPx((safeH + topStripBias) / 2 - centerY * zoom),
  };
}

interface GoalFramePlan {
  goal: GoalNode;
  frame: FrameNode | null;
  width: number;
  height: number;
  /** Local positions relative to the goal frame top-left (0, 0) */
  localBoxes: Map<string, NodeBox>;
  podColumns: string[][];
  dockedDiffIds: string[];
}

function planGoalGroup(
  goal: GoalNode,
  frame: FrameNode | null,
  pods: readonly AgentNode[],
  diffsByPod: ReadonlyMap<string, DiffNode[]>,
  edges: readonly CanvasEdge[],
  diffOwners: ReadonlyMap<string, string>,
  sizeMap: ReadonlyMap<string, NodeSize>,
  spacing: LayoutSpacing
): GoalFramePlan {
  const goalSize = sizeMap.get(goal.id)!;
  const { columns } = computeDependencyColumns(pods, edges, diffOwners, goal.spawnedTaskIds);

  const colUnits: PodUnitLayout[][] = columns.map((colPods) =>
    colPods.map((pod) => buildPodUnit(pod, diffsByPod.get(pod.id) ?? [], sizeMap, spacing))
  );

  const colWidths = colUnits.map((units) => Math.max(...units.map((u) => u.width)));
  const colHeights = colUnits.map(
    (units) =>
      units.reduce((sum, u) => sum + u.height, 0) + Math.max(0, units.length - 1) * spacing.rowGap
  );

  const innerHeight = Math.max(goalSize.height, ...colHeights, 0);
  const localBoxes = new Map<string, NodeBox>();

  // Place Goal card in leftmost anchor column, vertically centered in innerHeight
  const goalLocalX = spacing.framePadX;
  const goalLocalY = spacing.frameHeaderPad + roundPx((innerHeight - goalSize.height) / 2);
  localBoxes.set(goal.id, {
    x: goalLocalX,
    y: goalLocalY,
    width: goalSize.width,
    height: goalSize.height,
  });

  let cursorX = goalLocalX + goalSize.width;
  const dockedDiffIds: string[] = [];

  for (let c = 0; c < colUnits.length; c++) {
    cursorX += spacing.columnGap;
    const units = colUnits[c];
    const colH = colHeights[c];
    let unitY = spacing.frameHeaderPad + roundPx((innerHeight - colH) / 2);

    for (const unit of units) {
      for (const [id, box] of unit.localBoxes) {
        localBoxes.set(id, {
          x: cursorX + box.x,
          y: unitY + box.y,
          width: box.width,
          height: box.height,
        });
      }
      dockedDiffIds.push(...unit.diffIds);
      unitY += unit.height + spacing.rowGap;
    }

    cursorX += colWidths[c];
  }

  const width = roundPx(Math.max(MIN_NODE_SIZES.frame.width, cursorX + spacing.framePadX));
  const height = roundPx(
    Math.max(MIN_NODE_SIZES.frame.height, spacing.frameHeaderPad + innerHeight + spacing.framePadBottom)
  );

  if (frame) {
    localBoxes.set(frame.id, { x: 0, y: 0, width, height });
  }

  return {
    goal,
    frame,
    width,
    height,
    localBoxes,
    podColumns: columns.map((col) => col.map((p) => p.id)),
    dockedDiffIds,
  };
}

interface StandaloneBlock {
  sortKey: string;
  categoryRank: number;
  width: number;
  height: number;
  /** Local positions relative to block top-left (0, 0) */
  localBoxes: Map<string, NodeBox>;
}

/**
 * Pure, side-effect-free, deterministic responsive board layout engine.
 */
export function layoutBoard(
  nodes: readonly CanvasNode[],
  viewport: TidyViewport,
  options?: LayoutOptions
): LayoutResult {
  const spacing: LayoutSpacing = {
    ...DEFAULT_SPACING,
    ...(options?.spacing ?? {}),
  };
  const edges = options?.edges ?? [];

  if (nodes.length === 0) {
    const emptyBounds: LayoutBounds = {
      minX: 0,
      minY: 0,
      maxX: 0,
      maxY: 0,
      width: 0,
      height: 0,
    };
    return {
      positions: {},
      goalColumns: 0,
      bounds: emptyBounds,
      fitViewport: computeFitViewport(emptyBounds, viewport),
      goalGroups: [],
    };
  }

  // 1. Resolve sizes deterministically for every node
  const sizeMap = new Map<string, NodeSize>();
  for (const node of nodes) {
    sizeMap.set(node.id, resolveNodeSize(node, options?.measuredSizes));
  }

  const frames = nodes
    .filter((n): n is FrameNode => n.type === 'frame')
    .sort((a, b) => compareIds(a.id, b.id));
  const goals = nodes
    .filter((n): n is GoalNode => n.type === 'goal')
    .sort((a, b) => compareIds(a.id, b.id));
  const agents = nodes
    .filter((n): n is AgentNode => n.type === 'agent')
    .sort((a, b) => compareIds(a.id, b.id));
  const diffs = nodes
    .filter((n): n is DiffNode => n.type === 'diff')
    .sort((a, b) => compareIds(a.id, b.id));

  const agentById = new Map(agents.map((a) => [a.id, a]));
  const diffById = new Map(diffs.map((d) => [d.id, d]));

  // 2. Resolve diff -> owning pod mapping
  const diffOwners = resolveDiffOwners(agents, diffs, edges);
  const diffsByPod = new Map<string, DiffNode[]>();
  for (const [diffId, podId] of diffOwners) {
    const diff = diffById.get(diffId);
    if (!diff) continue;
    const list = diffsByPod.get(podId) ?? [];
    list.push(diff);
    diffsByPod.set(podId, list);
  }

  // 3. Assign pods (and their docked diffs) to goals deterministically
  const claimedPodIds = new Set<string>();
  const podsByGoal = new Map<string, AgentNode[]>();

  // First pass: explicit goal.spawnedTaskIds
  for (const goal of goals) {
    const list: AgentNode[] = [];
    for (const taskId of goal.spawnedTaskIds ?? []) {
      const pod = agentById.get(taskId);
      if (pod && !claimedPodIds.has(pod.id)) {
        claimedPodIds.add(pod.id);
        list.push(pod);
      }
    }
    podsByGoal.set(goal.id, list);
  }

  // Second pass: pods reachable from a goal or its pods via dependency edges
  for (const goal of goals) {
    const list = podsByGoal.get(goal.id)!;
    const ownedSet = new Set<string>([goal.id, ...list.map((p) => p.id)]);
    for (const pod of list) {
      for (const diff of diffsByPod.get(pod.id) ?? []) {
        ownedSet.add(diff.id);
      }
    }

    let expanded = true;
    while (expanded) {
      expanded = false;
      for (const edge of edges) {
        if (edge.kind !== 'dependency') continue;
        if (!ownedSet.has(edge.sourceId)) continue;
        const targetPod = agentById.get(edge.targetId);
        if (targetPod && !claimedPodIds.has(targetPod.id)) {
          claimedPodIds.add(targetPod.id);
          list.push(targetPod);
          ownedSet.add(targetPod.id);
          for (const diff of diffsByPod.get(targetPod.id) ?? []) {
            ownedSet.add(diff.id);
          }
          expanded = true;
        }
      }
    }
  }

  // 4. Match each goal to an existing non-operator FrameNode (if available)
  const claimedFrameIds = new Set<string>();
  const frameByGoal = new Map<string, FrameNode | null>();

  for (const goal of goals) {
    const memberNodes: CanvasNode[] = [goal];
    const goalPods = podsByGoal.get(goal.id) ?? [];
    for (const pod of goalPods) {
      memberNodes.push(pod);
      for (const diff of diffsByPod.get(pod.id) ?? []) {
        memberNodes.push(diff);
      }
    }

    const goalTitlePrefix = goal.title.trim().toLowerCase().slice(0, 18);
    let bestFrame: FrameNode | null = null;
    let bestScore = 0;

    for (const frame of frames) {
      if (claimedFrameIds.has(frame.id)) continue;
      if (frame.createdBy === 'operator') continue;

      let score = 0;
      for (const member of memberNodes) {
        if (isInsideFrame(member, frame)) {
          score += member.type === 'agent' ? 3 : 2;
        }
      }
      if (goalTitlePrefix.length >= 4 && frame.title.toLowerCase().includes(goalTitlePrefix)) {
        score += 5;
      }
      if (score > 0 && frame.createdBy === 'orchestrator') {
        score += 2;
      }

      if (score > bestScore || (score > 0 && score === bestScore && bestFrame && compareIds(frame.id, bestFrame.id) < 0)) {
        bestScore = score;
        bestFrame = frame;
      }
    }

    if (bestFrame) {
      claimedFrameIds.add(bestFrame.id);
    }
    frameByGoal.set(goal.id, bestFrame);
  }

  // 5. Plan each goal frame's internal dependency-column layout
  const goalPlans: GoalFramePlan[] = goals.map((goal) =>
    planGoalGroup(
      goal,
      frameByGoal.get(goal.id) ?? null,
      podsByGoal.get(goal.id) ?? [],
      diffsByPod,
      edges,
      diffOwners,
      sizeMap,
      spacing
    )
  );

  // Track all node IDs already placed inside goal groups
  const placedNodeIds = new Set<string>();
  for (const plan of goalPlans) {
    for (const id of plan.localBoxes.keys()) {
      placedNodeIds.add(id);
    }
  }

  // 6. Place goal frames in a responsive grid based on viewport width / zoom
  const positions: Record<string, NodeBox> = {};
  const goalGroups: GoalGroupSummary[] = [];
  const goalColumns = computeGoalColumns(
    goalPlans.map((p) => p.width),
    viewport,
    spacing.goalGapX
  );

  let goalRegionMaxX = spacing.originX;
  let goalRegionBottom = spacing.originY;

  if (goalPlans.length > 0) {
    let cursorY = spacing.originY;
    for (let i = 0; i < goalPlans.length; i += goalColumns) {
      const rowPlans = goalPlans.slice(i, i + goalColumns);
      let cursorX = spacing.originX;
      let rowHeight = 0;

      for (const plan of rowPlans) {
        for (const [id, local] of plan.localBoxes) {
          positions[id] = {
            x: roundPx(cursorX + local.x),
            y: roundPx(cursorY + local.y),
            width: local.width,
            height: local.height,
          };
        }

        goalGroups.push({
          goalId: plan.goal.id,
          frameId: plan.frame?.id ?? null,
          bounds: {
            x: roundPx(cursorX),
            y: roundPx(cursorY),
            width: plan.width,
            height: plan.height,
          },
          podColumns: plan.podColumns,
          dockedDiffIds: plan.dockedDiffIds,
        });

        cursorX += plan.width;
        goalRegionMaxX = Math.max(goalRegionMaxX, cursorX);
        cursorX += spacing.goalGapX;
        rowHeight = Math.max(rowHeight, plan.height);
      }

      cursorY += rowHeight;
      goalRegionBottom = cursorY;
      cursorY += spacing.goalGapY;
    }
  }

  // 7. Build standalone / user region blocks
  const standaloneFrames = frames.filter((f) => !claimedFrameIds.has(f.id));
  const remainingNonFrames = nodes
    .filter((n) => n.type !== 'frame' && !placedNodeIds.has(n.id))
    .sort((a, b) => compareIds(a.id, b.id));

  // Preserve standalone items enclosed inside user/operator frames
  const frameEnclosedIds = new Set<string>();
  const standaloneBlocks: StandaloneBlock[] = [];

  for (const frame of standaloneFrames) {
    const isOperatorFrame = frame.createdBy === 'operator';
    const enclosedCandidates = remainingNonFrames.filter((n) => {
      if (frameEnclosedIds.has(n.id) || !isInsideFrame(n, frame)) return false;
      // Keep diffs bound to their owning standalone pod rather than trapping them in another frame
      if (n.type === 'diff') {
        const ownerId = diffOwners.get(n.id);
        if (ownerId) {
          const ownerPod = agentById.get(ownerId);
          if (ownerPod && !isInsideFrame(ownerPod, frame)) {
            return false;
          }
        }
      }
      return true;
    });

    // Ensure diffs docked to an enclosed standalone pod travel with it
    const enclosedSet = new Set<string>(enclosedCandidates.map((n) => n.id));
    for (const candidate of enclosedCandidates) {
      if (candidate.type === 'agent') {
        for (const diff of diffsByPod.get(candidate.id) ?? []) {
          if (!placedNodeIds.has(diff.id) && !frameEnclosedIds.has(diff.id)) {
            enclosedSet.add(diff.id);
          }
        }
      }
    }

    for (const id of enclosedSet) {
      frameEnclosedIds.add(id);
    }

    const enclosedNodes = remainingNonFrames.filter((n) => enclosedSet.has(n.id));
    const localBoxes = new Map<string, NodeBox>();

    if (enclosedNodes.length === 0) {
      const baseSize = isOperatorFrame
        ? sizeMap.get(frame.id)!
        : { width: MIN_NODE_SIZES.frame.width, height: MIN_NODE_SIZES.frame.height };
      localBoxes.set(frame.id, { x: 0, y: 0, width: baseSize.width, height: baseSize.height });
      standaloneBlocks.push({
        sortKey: frame.id,
        categoryRank: 4,
        width: baseSize.width,
        height: baseSize.height,
        localBoxes,
      });
      continue;
    }

    // Build inner units (standalone pods with their docked diffs, plus individual items)
    const innerUnits: { sortKey: string; width: number; height: number; boxes: Map<string, NodeBox> }[] = [];
    const innerHandled = new Set<string>();

    for (const child of enclosedNodes) {
      if (innerHandled.has(child.id)) continue;
      if (child.type === 'agent') {
        const ownedDiffs = (diffsByPod.get(child.id) ?? []).filter((d) => enclosedSet.has(d.id));
        const unit = buildPodUnit(child, ownedDiffs, sizeMap, spacing);
        innerHandled.add(child.id);
        ownedDiffs.forEach((d) => innerHandled.add(d.id));
        innerUnits.push({
          sortKey: `0-${child.id}`,
          width: unit.width,
          height: unit.height,
          boxes: unit.localBoxes,
        });
      }
    }
    for (const child of enclosedNodes) {
      if (innerHandled.has(child.id)) continue;
      const sz = sizeMap.get(child.id)!;
      innerHandled.add(child.id);
      innerUnits.push({
        sortKey: `1-${child.id}`,
        width: sz.width,
        height: sz.height,
        boxes: new Map([[child.id, { x: 0, y: 0, width: sz.width, height: sz.height }]]),
      });
    }
    innerUnits.sort((a, b) => compareIds(a.sortKey, b.sortKey));

    // Pack inner units cleanly inside the frame (up to 2 columns if wider than single item)
    const targetInnerW = Math.max(
      sizeMap.get(frame.id)!.width - spacing.framePadX * 2,
      Math.max(...innerUnits.map((u) => u.width))
    );
    let ix = spacing.framePadX;
    let iy = spacing.frameHeaderPad;
    let rowH = 0;
    let maxRight = spacing.framePadX;

    for (const unit of innerUnits) {
      if (ix > spacing.framePadX && ix - spacing.framePadX + unit.width > targetInnerW) {
        ix = spacing.framePadX;
        iy += rowH + spacing.rowGap;
        rowH = 0;
      }
      for (const [id, box] of unit.boxes) {
        localBoxes.set(id, {
          x: roundPx(ix + box.x),
          y: roundPx(iy + box.y),
          width: box.width,
          height: box.height,
        });
      }
      maxRight = Math.max(maxRight, ix + unit.width);
      ix += unit.width + spacing.standaloneGapX;
      rowH = Math.max(rowH, unit.height);
    }

    const frameW = roundPx(
      Math.max(
        isOperatorFrame ? sizeMap.get(frame.id)!.width : MIN_NODE_SIZES.frame.width,
        maxRight + spacing.framePadX
      )
    );
    const frameH = roundPx(
      Math.max(
        isOperatorFrame ? sizeMap.get(frame.id)!.height : MIN_NODE_SIZES.frame.height,
        iy + rowH + spacing.framePadBottom
      )
    );
    localBoxes.set(frame.id, { x: 0, y: 0, width: frameW, height: frameH });

    standaloneBlocks.push({
      sortKey: frame.id,
      categoryRank: 4,
      width: frameW,
      height: frameH,
      localBoxes,
    });
  }

  // Standalone pods not enclosed in any user frame (ordered by dependency depth)
  const looseStandalonePods = remainingNonFrames.filter(
    (n): n is AgentNode => n.type === 'agent' && !frameEnclosedIds.has(n.id)
  );
  const { depths: standaloneDepths } = computeDependencyColumns(
    looseStandalonePods,
    edges,
    diffOwners
  );
  const dockedStandaloneDiffIds = new Set<string>();

  for (const pod of looseStandalonePods) {
    const ownedDiffs = (diffsByPod.get(pod.id) ?? []).filter(
      (d) => !placedNodeIds.has(d.id) && !frameEnclosedIds.has(d.id)
    );
    ownedDiffs.forEach((d) => dockedStandaloneDiffIds.add(d.id));
    const unit = buildPodUnit(pod, ownedDiffs, sizeMap, spacing);
    const depthTag = String(standaloneDepths.get(pod.id) ?? 0).padStart(4, '0');
    standaloneBlocks.push({
      sortKey: `${depthTag}-${pod.id}`,
      categoryRank: 1,
      width: unit.width,
      height: unit.height,
      localBoxes: unit.localBoxes,
    });
  }

  // Remaining individual standalone nodes (memory, orphaned diff, sticky)
  for (const node of remainingNonFrames) {
    if (
      frameEnclosedIds.has(node.id) ||
      node.type === 'agent' ||
      dockedStandaloneDiffIds.has(node.id)
    ) {
      continue;
    }
    const sz = sizeMap.get(node.id)!;
    const categoryRank =
      node.type === 'memory' ? 0 : node.type === 'diff' ? 2 : 3;
    standaloneBlocks.push({
      sortKey: node.id,
      categoryRank,
      width: sz.width,
      height: sz.height,
      localBoxes: new Map([[node.id, { x: 0, y: 0, width: sz.width, height: sz.height }]]),
    });
  }

  standaloneBlocks.sort(
    (a, b) => a.categoryRank - b.categoryRank || compareIds(a.sortKey, b.sortKey)
  );

  // 8. Pack standalone blocks into a responsive grid region below goal frames
  if (standaloneBlocks.length > 0) {
    const zoom = clampZoom(viewport.zoom);
    const safeW = Number.isFinite(viewport.width) && viewport.width > 0 ? viewport.width : 1280;
    const effectiveWorldWidth = Math.max(360, safeW / zoom);
    const goalRegionWidth = goalPlans.length > 0 ? goalRegionMaxX - spacing.originX : 0;
    const packMaxWidth = Math.max(effectiveWorldWidth, goalRegionWidth);

    let cursorX = spacing.originX;
    let cursorY =
      goalPlans.length > 0 ? goalRegionBottom + spacing.sectionGap : spacing.originY;
    let rowHeight = 0;

    for (const block of standaloneBlocks) {
      if (cursorX > spacing.originX && cursorX - spacing.originX + block.width > packMaxWidth) {
        cursorX = spacing.originX;
        cursorY += rowHeight + spacing.standaloneGapY;
        rowHeight = 0;
      }

      for (const [id, local] of block.localBoxes) {
        positions[id] = {
          x: roundPx(cursorX + local.x),
          y: roundPx(cursorY + local.y),
          width: local.width,
          height: local.height,
        };
      }

      cursorX += block.width + spacing.standaloneGapX;
      rowHeight = Math.max(rowHeight, block.height);
    }
  }

  // 9. Compute total bounds and fit-to-view camera
  const boxes = Object.values(positions);
  const minX = Math.min(...boxes.map((b) => b.x));
  const minY = Math.min(...boxes.map((b) => b.y));
  const maxX = Math.max(...boxes.map((b) => b.x + b.width));
  const maxY = Math.max(...boxes.map((b) => b.y + b.height));
  const bounds: LayoutBounds = {
    minX,
    minY,
    maxX,
    maxY,
    width: Math.max(0, maxX - minX),
    height: Math.max(0, maxY - minY),
  };

  return {
    positions,
    goalColumns,
    bounds,
    fitViewport: computeFitViewport(bounds, viewport),
    goalGroups,
  };
}

/**
 * Pure helper to apply a computed position map onto a Board without mutation.
 */
export function applyLayoutPositionsToBoard(
  board: Board,
  positions: Readonly<Record<string, NodeBox>>,
  viewport?: ViewportState
): Board {
  return {
    ...board,
    ...(viewport ? { viewport } : {}),
    nodes: board.nodes.map((node) => {
      const box = positions[node.id];
      if (!box) return node;
      return {
        ...node,
        x: box.x,
        y: box.y,
        width: box.width,
        height: box.height,
      };
    }),
  };
}
