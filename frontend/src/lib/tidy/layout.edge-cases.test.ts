/**
 * QA edge-case suite for the responsive Tidy layout engine.
 *
 * Run: node --test frontend/src/lib/tidy/*.test.ts   (Node >= 23, native TS stripping)
 *
 * Every scenario asserts the global invariants:
 *   - every node gets a finite, positive box
 *   - zero overlapping bounding boxes (non-frame vs non-frame, frame vs frame,
 *     goal-group bounds vs goal-group bounds, foreign nodes vs goal-group bounds)
 *   - a non-frame touching a frame is fully contained by it
 *   - dependency edges inside a goal group flow strictly left-to-right
 */
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type {
  AgentNode,
  Board,
  CanvasEdge,
  CanvasNode,
  DiffNode,
  FrameNode,
  GoalNode,
  MemoryNode,
  StickyNode,
} from '../../types/board';
import { interpolateBox } from './animate.ts';
import {
  applyLayoutPositionsToBoard,
  DEFAULT_SPACING,
  layoutBoard,
  type LayoutOptions,
  type LayoutResult,
  type NodeBox,
  type TidyViewport,
} from './layout.ts';

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

const NARROW: TidyViewport = { width: 800, height: 900, zoom: 1 };
const WIDE: TidyViewport = { width: 2560, height: 1440, zoom: 1 };
const VIEWPORTS: [string, TidyViewport][] = [
  ['narrow 800px', NARROW],
  ['wide 2560px', WIDE],
];

function goal(id: string, spawnedTaskIds: string[], opts: Partial<GoalNode> = {}): GoalNode {
  return {
    id,
    type: 'goal',
    title: `Goal ${id}`,
    prompt: `Prompt ${id}`,
    status: 'orchestrating',
    spawnedTaskIds,
    targetBranch: `workstream/${id}`,
    x: 0,
    y: 0,
    width: 356,
    height: 245,
    zIndex: 10,
    ...opts,
  };
}

function frame(id: string, opts: Partial<FrameNode> = {}): FrameNode {
  return {
    id,
    type: 'frame',
    title: `Workstream: ${id}`,
    phaseLabel: '01',
    tone: 'blue',
    createdBy: 'orchestrator',
    x: 0,
    y: 0,
    width: 440,
    height: 480,
    zIndex: 1,
    ...opts,
  };
}

function agent(
  id: string,
  opts: Partial<AgentNode> & { dependsOn?: string[] } = {}
): AgentNode {
  return {
    id,
    type: 'agent',
    persona: `P-${id}`,
    title: `Task ${id}`,
    summary: `Summary ${id}`,
    status: 'running',
    elapsedSeconds: 0,
    steps: [],
    logs: [],
    filesTouched: 0,
    x: 0,
    y: 0,
    width: 372,
    height: 256,
    zIndex: 11,
    ...opts,
  };
}

function diff(id: string, sourceAgentId: string | undefined, opts: Partial<DiffNode> = {}): DiffNode {
  return {
    id,
    type: 'diff',
    filePath: `src/${id}.ts`,
    language: 'typescript',
    summary: `Diff ${id}`,
    authorAgent: 'nobody-in-particular',
    reviewStatus: 'pending',
    lines: [],
    comments: [],
    sourceAgentId,
    x: 0,
    y: 0,
    width: 392,
    height: 326,
    zIndex: 11,
    ...opts,
  };
}

function sticky(id: string, x = 0, y = 0): StickyNode {
  return {
    id,
    type: 'sticky',
    text: `Sticky ${id}`,
    color: 'butter',
    author: 'Operator',
    x,
    y,
    width: 240,
    height: 132,
    zIndex: 14,
  };
}

function memory(id: string, x = 0, y = 0): MemoryNode {
  return {
    id,
    type: 'memory',
    title: `Memory ${id}`,
    entries: [],
    x,
    y,
    width: 356,
    height: 248,
    zIndex: 10,
  };
}

function dep(sourceId: string, targetId: string): CanvasEdge {
  return { id: `dep:${sourceId}->${targetId}`, sourceId, targetId, kind: 'dependency' };
}

function produces(sourceId: string, targetId: string): CanvasEdge {
  return { id: `prod:${sourceId}->${targetId}`, sourceId, targetId, kind: 'produces' };
}

function toBoard(nodes: CanvasNode[], edges: CanvasEdge[]): Board {
  return {
    id: 'qa-board',
    name: 'QA Board',
    subtitle: '',
    activeTeamId: 'team-qa',
    mountedDirectories: [],
    viewport: { x: 0, y: 0, zoom: 1 },
    simulationRunning: false,
    updatedAt: 'now',
    inboxItems: [],
    activities: [],
    chatMessages: [],
    nodes,
    edges,
  };
}

/** Deterministic PRNG (mulberry32) so "random" scattering is reproducible. */
function rng(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function shuffled<T>(items: readonly T[], seed: number): T[] {
  const rand = rng(seed);
  const out = [...items];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(rand() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

/**
 * Builds N goals, each with its own orchestrator frame, a small dependency
 * diamond of pods, and a docked diff on the first pod. Nodes start scattered.
 */
function buildManyGoalBoard(goalCount: number, seed = 7): { nodes: CanvasNode[]; edges: CanvasEdge[] } {
  const rand = rng(seed);
  const nodes: CanvasNode[] = [];
  const edges: CanvasEdge[] = [];
  const scatter = () => ({ x: Math.round(rand() * 6000) - 3000, y: Math.round(rand() * 6000) - 3000 });

  for (let g = 0; g < goalCount; g++) {
    const tag = String(g).padStart(2, '0');
    const gId = `goal-${tag}`;
    const podCount = 2 + (g % 3); // 2..4 pods per goal
    const podIds = Array.from({ length: podCount }, (_, i) => `pod-${tag}-${i}`);
    // Orchestrator frames are titled after their goal (as the backend does), but start scattered
    nodes.push(frame(`frame-${tag}`, { ...scatter(), title: `Workstream: Goal ${gId}`, width: 500 + (g % 4) * 120 }));
    nodes.push(goal(gId, podIds, scatter()));
    for (const id of podIds) nodes.push(agent(id, scatter()));
    nodes.push(diff(`diff-${tag}`, podIds[0], scatter()));
    edges.push(produces(podIds[0], `diff-${tag}`));
    edges.push(dep(gId, podIds[0]));
    for (let i = 1; i < podCount; i++) edges.push(dep(podIds[0], podIds[i]));
    if (podCount >= 3) edges.push(dep(podIds[1], podIds[podCount - 1]));
  }
  for (let s = 0; s < 6; s++) nodes.push(sticky(`sticky-${s}`, scatter().x, scatter().y));
  nodes.push(memory('mem-shared', 9000, 9000));
  return { nodes, edges };
}

// ---------------------------------------------------------------------------
// Invariant checkers
// ---------------------------------------------------------------------------

function overlaps(a: NodeBox, b: NodeBox): boolean {
  return a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y;
}

function contains(outer: NodeBox, inner: NodeBox): boolean {
  return (
    inner.x >= outer.x &&
    inner.y >= outer.y &&
    inner.x + inner.width <= outer.x + outer.width &&
    inner.y + inner.height <= outer.y + outer.height
  );
}

const fmt = (b: NodeBox) => `(${b.x},${b.y} ${b.width}x${b.height})`;

function assertInvariants(nodes: readonly CanvasNode[], edges: readonly CanvasEdge[], res: LayoutResult): void {
  const { positions, goalGroups } = res;

  // Finite, positive boxes for every node; nothing extra
  assert.equal(Object.keys(positions).length, new Set(nodes.map((n) => n.id)).size, 'position count mismatch');
  for (const n of nodes) {
    const b = positions[n.id];
    assert.ok(b, `missing position for ${n.id}`);
    for (const v of [b.x, b.y, b.width, b.height]) assert.ok(Number.isFinite(v), `non-finite box for ${n.id}`);
    assert.ok(b.width > 0 && b.height > 0, `non-positive size for ${n.id}`);
  }
  for (const v of [res.fitViewport.x, res.fitViewport.y, res.fitViewport.zoom]) {
    assert.ok(Number.isFinite(v), 'fitViewport must be finite');
  }
  assert.ok(res.fitViewport.zoom > 0);

  const nonFrames = nodes.filter((n) => n.type !== 'frame');
  const frames = nodes.filter((n) => n.type === 'frame');

  for (let i = 0; i < nonFrames.length; i++) {
    for (let j = i + 1; j < nonFrames.length; j++) {
      const a = positions[nonFrames[i].id];
      const b = positions[nonFrames[j].id];
      assert.ok(!overlaps(a, b), `overlap: ${nonFrames[i].id} ${fmt(a)} vs ${nonFrames[j].id} ${fmt(b)}`);
    }
  }
  for (let i = 0; i < frames.length; i++) {
    for (let j = i + 1; j < frames.length; j++) {
      const a = positions[frames[i].id];
      const b = positions[frames[j].id];
      assert.ok(!overlaps(a, b), `frame overlap: ${frames[i].id} ${fmt(a)} vs ${frames[j].id} ${fmt(b)}`);
    }
  }
  for (const f of frames) {
    for (const n of nonFrames) {
      if (overlaps(positions[f.id], positions[n.id])) {
        assert.ok(contains(positions[f.id], positions[n.id]), `${n.id} straddles frame ${f.id}`);
      }
    }
  }

  // Goal group bounds never overlap each other, and only members live inside them
  for (let i = 0; i < goalGroups.length; i++) {
    for (let j = i + 1; j < goalGroups.length; j++) {
      assert.ok(
        !overlaps(goalGroups[i].bounds, goalGroups[j].bounds),
        `goal groups ${goalGroups[i].goalId} and ${goalGroups[j].goalId} overlap`
      );
    }
  }
  for (const g of goalGroups) {
    const members = new Set<string>([g.goalId, ...g.podColumns.flat(), ...g.dockedDiffIds]);
    if (g.frameId) members.add(g.frameId);
    for (const id of members) {
      assert.ok(contains(g.bounds, positions[id]), `member ${id} outside goal group ${g.goalId}`);
    }
    for (const n of nodes) {
      if (members.has(n.id)) continue;
      assert.ok(!overlaps(g.bounds, positions[n.id]), `foreign node ${n.id} intrudes into goal group ${g.goalId}`);
    }
  }

  assertDependenciesLeftToRight(nodes, edges, res);
}

/** Inside a goal group, every dependency edge must point strictly rightwards. */
function assertDependenciesLeftToRight(
  nodes: readonly CanvasNode[],
  edges: readonly CanvasEdge[],
  res: LayoutResult
): void {
  const groupOf = new Map<string, string>();
  for (const g of res.goalGroups) {
    for (const id of [g.goalId, ...g.podColumns.flat(), ...g.dockedDiffIds]) groupOf.set(id, g.goalId);
  }
  const typeOf = new Map(nodes.map((n) => [n.id, n.type]));
  for (const e of edges) {
    if (e.kind !== 'dependency') continue;
    if (e.sourceId === e.targetId) continue;
    const gs = groupOf.get(e.sourceId);
    if (!gs || gs !== groupOf.get(e.targetId)) continue;
    if (typeOf.get(e.targetId) !== 'agent') continue;
    const s = res.positions[e.sourceId];
    const t = res.positions[e.targetId];
    assert.ok(
      s.x + s.width < t.x,
      `dependency ${e.sourceId} -> ${e.targetId} not left-to-right: ${fmt(s)} vs ${fmt(t)}`
    );
  }
  // Pod columns themselves must be strictly increasing in X
  for (const g of res.goalGroups) {
    for (let c = 1; c < g.podColumns.length; c++) {
      const prevRight = Math.max(...g.podColumns[c - 1].map((id) => res.positions[id].x + res.positions[id].width));
      for (const id of g.podColumns[c]) {
        assert.ok(res.positions[id].x > prevRight, `column ${c} pod ${id} not right of column ${c - 1}`);
      }
    }
  }
}

function tidy(nodes: readonly CanvasNode[], edges: readonly CanvasEdge[], vp: TidyViewport, opts: LayoutOptions = {}) {
  const res = layoutBoard(nodes, vp, { edges, ...opts });
  assertInvariants(nodes, edges, res);
  return res;
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

describe('QA edge cases — empty & single', () => {
  for (const [label, vp] of VIEWPORTS) {
    it(`empty canvas (${label}) returns no positions, zeroed finite bounds and a usable camera`, () => {
      const res = layoutBoard([], vp);
      assert.deepEqual(res.positions, {});
      assert.deepEqual(res.goalGroups, []);
      assert.equal(res.goalColumns, 0);
      assert.deepEqual(res.bounds, { minX: 0, minY: 0, maxX: 0, maxY: 0, width: 0, height: 0 });
      assert.ok(Number.isFinite(res.fitViewport.x) && Number.isFinite(res.fitViewport.y));
      assert.ok(res.fitViewport.zoom > 0);
      // JSON-safe (no Infinity/NaN leaking into persisted viewport)
      assert.deepEqual(JSON.parse(JSON.stringify(res)), res);
    });
  }

  it('canvas with only edges that reference missing nodes does not crash', () => {
    const res = layoutBoard([], NARROW, { edges: [dep('ghost-a', 'ghost-b')] });
    assert.deepEqual(res.positions, {});
  });

  it('single frameless goal with no pods sits at the origin in one column', () => {
    const g = goal('g-solo', [], { x: 4000, y: -900 });
    const res = tidy([g], [], NARROW);
    assert.equal(res.goalColumns, 1);
    assert.equal(res.goalGroups.length, 1);
    assert.equal(res.goalGroups[0].frameId, null);
    assert.deepEqual(res.goalGroups[0].podColumns, []);
    assert.equal(res.positions['g-solo'].x, DEFAULT_SPACING.originX + DEFAULT_SPACING.framePadX);
    assert.ok(res.positions['g-solo'].y >= DEFAULT_SPACING.originY + DEFAULT_SPACING.frameHeaderPad);
  });

  it('single goal with frame + one pod: identical layout on narrow and wide viewports', () => {
    const nodes: CanvasNode[] = [frame('f1'), goal('g1', ['p1']), agent('p1')];
    const edges = [dep('g1', 'p1')];
    const n = tidy(nodes, edges, NARROW);
    const w = tidy(nodes, edges, WIDE);
    // One goal cannot wrap, so geometry must not depend on viewport width
    assert.deepEqual(n.positions, w.positions);
    assert.ok(contains(n.positions['f1'], n.positions['p1']));
  });

  it('single standalone sticky is placed at the origin', () => {
    const res = tidy([sticky('s1', 5000, 5000)], [], NARROW);
    assert.equal(res.positions['s1'].x, DEFAULT_SPACING.originX);
    assert.equal(res.positions['s1'].y, DEFAULT_SPACING.originY);
  });
});

describe('QA edge cases — many goals & responsive wrapping', () => {
  const { nodes, edges } = buildManyGoalBoard(12);

  for (const [label, vp] of VIEWPORTS) {
    it(`12 goals with frames, diffs and stickies (${label}) have zero overlaps and LTR deps`, () => {
      const res = tidy(nodes, edges, vp);
      assert.equal(res.goalGroups.length, 12);
      // every goal is bound to its own orchestrator frame
      for (const g of res.goalGroups) assert.ok(g.frameId, `goal ${g.goalId} lost its frame`);
      assert.equal(new Set(res.goalGroups.map((g) => g.frameId)).size, 12);
    });
  }

  it('narrow (800px) stacks goals in 1 column; wide (2560px) uses more columns and a shorter board', () => {
    // 12 compact goals (1 pod each) so that several fit side-by-side at 2560px
    const compact: CanvasNode[] = [];
    const compactEdges: CanvasEdge[] = [];
    for (let g = 0; g < 12; g++) {
      const tag = String(g).padStart(2, '0');
      compact.push(frame(`cf-${tag}`, { title: `Workstream: Goal cg-${tag}`, x: g * 50, y: g * 50 }));
      compact.push(goal(`cg-${tag}`, [`cp-${tag}`]), agent(`cp-${tag}`));
      compactEdges.push(dep(`cg-${tag}`, `cp-${tag}`));
    }
    const narrow = tidy(compact, compactEdges, NARROW);
    const wide = tidy(compact, compactEdges, WIDE);
    assert.equal(narrow.goalColumns, 1);
    assert.ok(wide.goalColumns >= 2, `wide got ${wide.goalColumns} columns`);
    assert.ok(wide.bounds.height < narrow.bounds.height);
    for (const g of narrow.goalGroups) assert.equal(g.bounds.x, DEFAULT_SPACING.originX);
    const rows = new Map<number, number>();
    for (const g of wide.goalGroups) rows.set(g.bounds.y, (rows.get(g.bounds.y) ?? 0) + 1);
    assert.ok([...rows.values()].some((count) => count >= 2));
    // Every row fits inside the wide viewport at zoom 1
    for (const g of wide.goalGroups) {
      assert.ok(g.bounds.x + g.bounds.width <= DEFAULT_SPACING.originX + WIDE.width, `${g.goalId} overflows 2560px`);
    }
  });

  it('wide multi-column goals (3-4 dependency columns ≈ 1.7-2.1k px each) fall back to 1 column even at 2560px', () => {
    // Observation, not a bug: goal frames wider than half the viewport cannot pair up.
    const res = tidy(nodes, edges, WIDE);
    assert.equal(res.goalColumns, 1);
    assert.equal(res.fitViewport.zoom, 0.28, 'tall 12-goal stack clamps to minimum zoom (does not fully fit)');
  });

  it('goal columns never decrease as the viewport widens (800 → 2560 in 160px steps)', () => {
    let prev = 0;
    for (let w = 800; w <= 2560; w += 160) {
      const res = tidy(nodes, edges, { width: w, height: 900, zoom: 1 });
      assert.ok(res.goalColumns >= prev, `columns dropped from ${prev} to ${res.goalColumns} at ${w}px`);
      prev = res.goalColumns;
    }
  });

  it('standalone region always sits below the whole goal region', () => {
    for (const [, vp] of VIEWPORTS) {
      const res = tidy(nodes, edges, vp);
      const goalBottom = Math.max(...res.goalGroups.map((g) => g.bounds.y + g.bounds.height));
      for (const id of ['sticky-0', 'sticky-5', 'mem-shared']) {
        assert.ok(res.positions[id].y >= goalBottom + DEFAULT_SPACING.sectionGap, `${id} not below goals`);
      }
    }
  });

  it('output is invariant under seeded shuffles of node and edge order', () => {
    const base = layoutBoard(nodes, WIDE, { edges });
    for (const seed of [1, 2, 3, 42]) {
      const res = layoutBoard(shuffled(nodes, seed), WIDE, { edges: shuffled(edges, seed + 100) });
      assert.deepEqual(res, base, `shuffle seed ${seed} changed the layout`);
    }
  });
});

describe('QA edge cases — deep dependency chains', () => {
  const DEPTH = 15;
  const ids = Array.from({ length: DEPTH }, (_, i) => `chain-${String(i).padStart(2, '0')}`);

  it(`goal with a ${DEPTH}-deep inline dependsOn chain lays out one pod per column, strictly LTR`, () => {
    // Insert in reverse so ordering cannot come from input order
    const pods = ids.map((id, i) => agent(id, i === 0 ? {} : { dependsOn: [ids[i - 1]] })).reverse();
    const nodes: CanvasNode[] = [frame('f-chain'), goal('g-chain', [...ids].reverse()), ...pods];
    for (const [, vp] of VIEWPORTS) {
      const res = tidy(nodes, [], vp);
      const group = res.goalGroups[0];
      assert.equal(group.podColumns.length, DEPTH);
      group.podColumns.forEach((col, i) => assert.deepEqual(col, [ids[i]]));
      for (let i = 1; i < DEPTH; i++) {
        const a = res.positions[ids[i - 1]];
        const b = res.positions[ids[i]];
        assert.equal(b.x, a.x + a.width + DEFAULT_SPACING.columnGap);
      }
      assert.ok(contains(res.positions['f-chain'], res.positions[ids[DEPTH - 1]]));
    }
  });

  it('deep chain via edges with diff gates between every hop stays LTR past each docked diff', () => {
    const nodes: CanvasNode[] = [goal('g-gated', ids)];
    const edges: CanvasEdge[] = [];
    ids.forEach((id, i) => {
      nodes.push(agent(id));
      if (i < DEPTH - 1) {
        nodes.push(diff(`gate-${i}`, id));
        edges.push(produces(id, `gate-${i}`), dep(`gate-${i}`, ids[i + 1]));
      }
    });
    const res = tidy(nodes, edges, NARROW);
    for (let i = 0; i < DEPTH - 1; i++) {
      const gate = res.positions[`gate-${i}`];
      const next = res.positions[ids[i + 1]];
      assert.ok(next.x >= gate.x + gate.width + DEFAULT_SPACING.columnGap, `pod ${ids[i + 1]} overlaps gate ${i}`);
    }
  });

  it('longest-path layering: a shortcut edge does not pull a deep pod left', () => {
    // a -> b -> c -> d and a -> d : d must sit in column 3, not column 1
    const nodes: CanvasNode[] = [goal('g-lp', ['a', 'b', 'c', 'd']), agent('a'), agent('b'), agent('c'), agent('d')];
    const edges = [dep('a', 'b'), dep('b', 'c'), dep('c', 'd'), dep('a', 'd')];
    const res = tidy(nodes, edges, NARROW);
    assert.deepEqual(res.goalGroups[0].podColumns, [['a'], ['b'], ['c'], ['d']]);
  });

  it('wide fan-out (1 root -> 12 siblings -> 1 sink) stacks siblings without overlap', () => {
    const sibs = Array.from({ length: 12 }, (_, i) => `sib-${String(i).padStart(2, '0')}`);
    const nodes: CanvasNode[] = [goal('g-fan', ['root', ...sibs, 'sink']), agent('root'), agent('sink')];
    const edges: CanvasEdge[] = [];
    for (const s of sibs) {
      nodes.push(agent(s));
      edges.push(dep('root', s), dep(s, 'sink'));
    }
    const res = tidy(nodes, edges, NARROW);
    assert.equal(res.goalGroups[0].podColumns[1].length, 12);
    const xs = new Set(sibs.map((s) => res.positions[s].x));
    assert.equal(xs.size, 1, 'siblings should share a column X');
  });

  it('self-dependency and dependsOn on unknown names are ignored safely', () => {
    const nodes: CanvasNode[] = [
      goal('g-self', ['s1', 's2']),
      agent('s1', { dependsOn: ['s1', 'does-not-exist', '  '] }),
      agent('s2', { dependsOn: ['s1'] }),
    ];
    const res = tidy(nodes, [dep('s1', 's1')], NARROW);
    assert.deepEqual(res.goalGroups[0].podColumns, [['s1'], ['s2']]);
  });

  it('pod reachable from a goal only via a dependency edge is pulled into that goal group', () => {
    const nodes: CanvasNode[] = [goal('g-pull', ['listed']), agent('listed'), agent('unlisted')];
    const res = tidy(nodes, [dep('listed', 'unlisted')], NARROW);
    assert.deepEqual(res.goalGroups[0].podColumns, [['listed'], ['unlisted']]);
  });

  it('cross-goal dependency and a pod listed by two goals are placed exactly once without overlap', () => {
    const nodes: CanvasNode[] = [
      goal('g-a', ['shared', 'a1']),
      goal('g-b', ['shared', 'b1']),
      agent('shared'),
      agent('a1'),
      agent('b1'),
    ];
    const res = tidy(nodes, [dep('a1', 'b1')], WIDE);
    const owners = res.goalGroups.filter((g) => g.podColumns.flat().includes('shared'));
    assert.equal(owners.length, 1);
    assert.equal(owners[0].goalId, 'g-a', 'first goal by id should claim the shared pod');
  });
});

describe('QA edge cases — very large pods', () => {
  it('oversized measured pods widen their column and push later columns right', () => {
    const nodes: CanvasNode[] = [
      frame('f-big'),
      goal('g-big', ['huge', 'small', 'after']),
      agent('huge'),
      agent('small'),
      agent('after'),
    ];
    const edges = [dep('g-big', 'huge'), dep('g-big', 'small'), dep('huge', 'after'), dep('small', 'after')];
    const measuredSizes = { huge: { width: 1800, height: 1400 }, after: { width: 900, height: 2200 } };
    for (const [, vp] of VIEWPORTS) {
      const res = tidy(nodes, edges, vp, { measuredSizes });
      assert.equal(res.positions['huge'].width, 1800);
      assert.equal(res.positions['after'].height, 2200);
      assert.equal(res.positions['huge'].x, res.positions['small'].x);
      assert.equal(res.positions['after'].x, res.positions['huge'].x + 1800 + DEFAULT_SPACING.columnGap);
      assert.ok(contains(res.positions['f-big'], res.positions['after']));
    }
  });

  it('a single pod wider than the narrow viewport still produces a valid single-column layout', () => {
    const nodes: CanvasNode[] = [goal('g-wide', ['w1']), agent('w1', { width: 4000, height: 3000 }), goal('g-two', [])];
    const res = tidy(nodes, [], NARROW);
    assert.equal(res.goalColumns, 1);
    assert.ok(res.fitViewport.zoom >= 0.28, 'zoom clamps to engine minimum instead of collapsing');
  });

  it('tiny / zero / NaN sizes fall back to minimum sizes without overlaps', () => {
    const nodes: CanvasNode[] = [
      goal('g-tiny', ['t1', 't2'], { width: 0, height: Number.NaN }),
      agent('t1', { width: -50, height: 1 }),
      agent('t2', { width: Number.POSITIVE_INFINITY, height: 10 }),
      sticky('s-tiny'),
    ];
    const res = tidy(nodes, [dep('t1', 't2')], NARROW, {
      measuredSizes: { 's-tiny': { width: Number.NaN, height: 0 } },
    });
    assert.ok(res.positions['t1'].width >= 280 && res.positions['t2'].width >= 280);
  });

  it('large standalone pods with docked diffs (many per pod) do not overlap each other', () => {
    const nodes: CanvasNode[] = [];
    const edges: CanvasEdge[] = [];
    for (let p = 0; p < 6; p++) {
      nodes.push(agent(`solo-${p}`, { width: 900, height: 700 }));
      for (let d = 0; d < 4; d++) {
        nodes.push(diff(`solo-${p}-d${d}`, `solo-${p}`, { width: 600, height: 500 }));
        edges.push(produces(`solo-${p}`, `solo-${p}-d${d}`));
      }
    }
    for (const [, vp] of VIEWPORTS) {
      const res = tidy(nodes, edges, vp);
      for (let p = 0; p < 6; p++) {
        const pod = res.positions[`solo-${p}`];
        assert.equal(res.positions[`solo-${p}-d0`].x, pod.x + pod.width + DEFAULT_SPACING.diffDockGap);
      }
    }
  });
});

describe('QA edge cases — many standalone stickies', () => {
  const stickies = Array.from({ length: 60 }, (_, i) => sticky(`st-${String(i).padStart(2, '0')}`, 300, 300));

  it('60 stacked stickies at narrow width pack within the viewport width with no overlaps', () => {
    const res = tidy(stickies, [], NARROW);
    for (const s of stickies) {
      const b = res.positions[s.id];
      assert.ok(b.x + b.width <= DEFAULT_SPACING.originX + NARROW.width, `${s.id} exceeds narrow pack width`);
    }
  });

  it('wide viewport uses fewer rows than narrow for the same stickies', () => {
    const rowsOf = (res: LayoutResult) => new Set(stickies.map((s) => res.positions[s.id].y)).size;
    const n = tidy(stickies, [], NARROW);
    const w = tidy(stickies, [], WIDE);
    assert.ok(rowsOf(w) < rowsOf(n), `wide rows ${rowsOf(w)} should be < narrow rows ${rowsOf(n)}`);
  });

  it('stickies are packed in id order (row-major reading order)', () => {
    const res = tidy(shuffled(stickies, 9), [], NARROW);
    const ordered = [...stickies].sort((a, b) => {
      const pa = res.positions[a.id];
      const pb = res.positions[b.id];
      return pa.y - pb.y || pa.x - pb.x;
    });
    assert.deepEqual(ordered.map((s) => s.id), stickies.map((s) => s.id));
  });

  it('sticky dragged on top of a goal frame is evicted to the standalone region', () => {
    const nodes: CanvasNode[] = [
      frame('f-g', { x: 0, y: 0, width: 900, height: 600 }),
      goal('g-host', ['ph'], { x: 20, y: 80 }),
      agent('ph', { x: 420, y: 80 }),
      sticky('intruder', 200, 200),
    ];
    const res = tidy(nodes, [], NARROW);
    assert.ok(!overlaps(res.positions['f-g'], res.positions['intruder']));
  });

  it('stickies inside nested operator frames never overlap the frames they are not in', () => {
    const nodes: CanvasNode[] = [
      frame('uf-outer', { createdBy: 'operator', x: 0, y: 0, width: 1200, height: 900 }),
      frame('uf-inner', { createdBy: 'operator', x: 100, y: 100, width: 500, height: 400 }),
      sticky('in-inner', 200, 200),
      sticky('in-outer', 900, 700),
    ];
    for (const [, vp] of VIEWPORTS) tidy(nodes, [], vp);
  });

  it('orphan diff (dangling sourceAgentId) is placed as a standalone card', () => {
    const nodes: CanvasNode[] = [goal('g-x', ['px']), agent('px'), diff('orphan', 'ghost-pod')];
    const res = tidy(nodes, [], NARROW);
    assert.ok(!res.goalGroups[0].dockedDiffIds.includes('orphan'));
  });
});

describe('QA edge cases — degenerate viewports', () => {
  const { nodes, edges } = buildManyGoalBoard(4, 3);
  const cases: [string, TidyViewport][] = [
    ['zero width', { width: 0, height: 0, zoom: 1 }],
    ['NaN size & zoom', { width: Number.NaN, height: Number.NaN, zoom: Number.NaN }],
    ['zero zoom', { width: 1280, height: 800, zoom: 0 }],
    ['extreme zoom-out', { width: 800, height: 600, zoom: 0.01 }],
    ['extreme zoom-in', { width: 2560, height: 1440, zoom: 50 }],
  ];
  for (const [label, vp] of cases) {
    it(`${label} still yields a valid, overlap-free layout`, () => {
      tidy(nodes, edges, vp);
    });
  }
});

describe('QA edge cases — repeated Tidy idempotency', () => {
  const { nodes, edges } = buildManyGoalBoard(11, 21);
  nodes.push(
    frame('uf-notes', { createdBy: 'operator', x: -5000, y: -5000, width: 600, height: 400 }),
    sticky('uf-note-1', -4900, -4800),
    sticky('uf-note-2', -4600, -4800),
    agent('loner', { x: 7000, y: 7000 }),
    diff('loner-diff', 'loner', { x: 7400, y: 7000 })
  );
  edges.push(produces('loner', 'loner-diff'));

  for (const [label, vp] of VIEWPORTS) {
    it(`5 consecutive Tidy runs on a complex board (${label}) are byte-identical after the first`, () => {
      let board = toBoard(nodes, edges);
      const first = tidy(board.nodes, board.edges, vp);
      board = applyLayoutPositionsToBoard(board, first.positions, first.fitViewport);
      const firstJson = JSON.stringify(first);
      for (let run = 2; run <= 5; run++) {
        const next = layoutBoard(board.nodes, vp, { edges: board.edges });
        assert.equal(JSON.stringify(next), firstJson, `run ${run} drifted`);
        board = applyLayoutPositionsToBoard(board, next.positions, next.fitViewport);
      }
      // Operator frame content survives repeated tidies
      assert.ok(contains(first.positions['uf-notes'], first.positions['uf-note-1']));
      assert.ok(contains(first.positions['uf-notes'], first.positions['uf-note-2']));
    });
  }

  function assertMidAnimationConverges(board: Board, vp: TidyViewport): void {
    const final = layoutBoard(board.nodes, vp, { edges: board.edges });
    for (const t of [0.25, 0.5, 0.9]) {
      const midPositions: Record<string, NodeBox> = {};
      for (const n of board.nodes) {
        midPositions[n.id] = interpolateBox({ x: n.x, y: n.y, width: n.width, height: n.height }, final.positions[n.id], t);
      }
      const midBoard = applyLayoutPositionsToBoard(board, midPositions);
      const again = layoutBoard(midBoard.nodes, vp, { edges: board.edges });
      assertInvariants(midBoard.nodes, board.edges, again);
      assert.deepEqual(again.positions, final.positions, `mid-animation re-tidy at t=${t} diverged`);
    }
  }

  it('Tidy re-triggered mid-animation converges when goal frames are title-matched', () => {
    assertMidAnimationConverges(toBoard(nodes, edges), WIDE);
  });

  it(
    'Tidy re-triggered mid-animation converges when goal frames are matched by geometry only (preset-style titles)',
    { todo: 'QA-TIDY-01: frame↔goal matching uses live (interpolated) positions; see docs/qa/tidy-layout-report.md' },
    () => {
      // Frames carry generic titles, so goal↔frame binding comes purely from which frame encloses the members.
      const geo = buildManyGoalBoard(6, 5);
      const retitled = geo.nodes.map((n) => (n.type === 'frame' ? { ...n, title: `Phase ${n.id}` } : n));
      // Start from a tidy state where every frame wraps its goal, then perturb by shuffling frame positions.
      const settled = layoutBoard(retitled, WIDE, { edges: geo.edges });
      let board = applyLayoutPositionsToBoard(toBoard(retitled, geo.edges), settled.positions);
      board = {
        ...board,
        nodes: board.nodes.map((n, i) => (n.type === 'frame' ? { ...n, x: n.x + (i % 3) * 700, y: n.y - (i % 2) * 500 } : n)),
      };
      assertMidAnimationConverges(board, WIDE);
    }
  );

  it('switching viewport narrow → wide → narrow returns to the original narrow layout', () => {
    let board = toBoard(nodes, edges);
    const n1 = layoutBoard(board.nodes, NARROW, { edges });
    board = applyLayoutPositionsToBoard(board, n1.positions, n1.fitViewport);
    const w = layoutBoard(board.nodes, WIDE, { edges });
    board = applyLayoutPositionsToBoard(board, w.positions, w.fitViewport);
    const n2 = layoutBoard(board.nodes, NARROW, { edges });
    assert.deepEqual(n2.positions, n1.positions);
  });

  it('layoutBoard does not mutate its inputs', () => {
    const snapshotNodes = JSON.stringify(nodes);
    const snapshotEdges = JSON.stringify(edges);
    layoutBoard(nodes, NARROW, { edges });
    assert.equal(JSON.stringify(nodes), snapshotNodes);
    assert.equal(JSON.stringify(edges), snapshotEdges);
  });
});

describe('QA observations — standalone dependency ordering', () => {
  it('standalone pods with deps are packed in dependency order (row-major) — documents wrap behaviour', () => {
    const chain = ['sa', 'sb', 'sc', 'sd', 'se'];
    const nodes: CanvasNode[] = chain.map((id, i) => agent(id, { x: 9000 - i * 500, y: 0 }));
    const edges = chain.slice(1).map((id, i) => dep(chain[i], id));
    const res = tidy(nodes, edges, NARROW);
    const readingOrder = [...chain].sort((a, b) => {
      const pa = res.positions[a];
      const pb = res.positions[b];
      return pa.y - pb.y || pa.x - pb.x;
    });
    assert.deepEqual(readingOrder, chain, 'standalone chain should follow reading order');
    // NOTE: once the row wraps at 800px, 'sc' lands at originX on row 2 — i.e. left of 'sb'.
    // Strict left-to-right is only guaranteed inside goal groups; see docs/qa/tidy-layout-report.md.
    assert.ok(res.positions['sc'].x < res.positions['sb'].x, 'expected wrap on narrow viewport');
  });
});
