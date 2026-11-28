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
import {
  applyLayoutPositionsToBoard,
  computeGoalColumns,
  DEFAULT_SPACING,
  layoutBoard,
  type GoalGroupSummary,
  type NodeBox,
} from './layout.ts';

function makeGoal(id: string, title: string, spawnedTaskIds: string[], x = 0, y = 0): GoalNode {
  return {
    id,
    type: 'goal',
    title,
    prompt: `Prompt for ${title}`,
    status: 'orchestrating',
    spawnedTaskIds,
    targetBranch: `workstream/${id}`,
    x,
    y,
    width: 356,
    height: 245,
    zIndex: 10,
  };
}

function makeFrame(
  id: string,
  title: string,
  opts: Partial<FrameNode> = {}
): FrameNode {
  return {
    id,
    type: 'frame',
    title,
    phaseLabel: '01',
    tone: 'blue',
    x: 0,
    y: 0,
    width: 440,
    height: 480,
    zIndex: 1,
    ...opts,
  };
}

function makeAgent(
  id: string,
  persona: string,
  opts: Partial<AgentNode> & { dependsOn?: string[] } = {}
): AgentNode {
  return {
    id,
    type: 'agent',
    persona,
    title: `${persona} task`,
    summary: `Summary for ${persona}`,
    status: 'running',
    elapsedSeconds: 10,
    steps: [],
    logs: [],
    filesTouched: 1,
    x: 0,
    y: 0,
    width: 372,
    height: 256,
    zIndex: 11,
    ...opts,
  };
}

function makeDiff(
  id: string,
  filePath: string,
  opts: Partial<DiffNode> = {}
): DiffNode {
  return {
    id,
    type: 'diff',
    filePath,
    language: 'typescript',
    summary: `Diff for ${filePath}`,
    authorAgent: 'Mateo',
    reviewStatus: 'pending',
    lines: [],
    comments: [],
    x: 0,
    y: 0,
    width: 392,
    height: 326,
    zIndex: 11,
    ...opts,
  };
}

function makeSticky(id: string, text: string, x = 0, y = 0): StickyNode {
  return {
    id,
    type: 'sticky',
    text,
    color: 'butter',
    author: 'Operator',
    x,
    y,
    width: 240,
    height: 132,
    zIndex: 14,
  };
}

function makeMemory(id: string, title: string, x = 0, y = 0): MemoryNode {
  return {
    id,
    type: 'memory',
    title,
    entries: [],
    x,
    y,
    width: 356,
    height: 248,
    zIndex: 10,
  };
}

function boxesOverlap(a: NodeBox, b: NodeBox): boolean {
  return (
    a.x < b.x + b.width &&
    a.x + a.width > b.x &&
    a.y < b.y + b.height &&
    a.y + a.height > b.y
  );
}

function boxContains(outer: NodeBox, inner: NodeBox): boolean {
  return (
    inner.x >= outer.x &&
    inner.y >= outer.y &&
    inner.x + inner.width <= outer.x + outer.width &&
    inner.y + inner.height <= outer.y + outer.height
  );
}

function assertNoOverlaps(
  nodes: readonly CanvasNode[],
  positions: Record<string, NodeBox>,
  goalGroups: readonly GoalGroupSummary[]
): void {
  const nonFrames = nodes.filter((n) => n.type !== 'frame');
  const frames = nodes.filter((n) => n.type === 'frame');

  // Every node must have a valid finite position
  for (const node of nodes) {
    const box = positions[node.id];
    assert.ok(box, `Missing position for node ${node.id}`);
    assert.ok(Number.isFinite(box.x) && Number.isFinite(box.y));
    assert.ok(box.width > 0 && box.height > 0);
  }

  // 1. No two non-frame nodes may overlap
  for (let i = 0; i < nonFrames.length; i++) {
    for (let j = i + 1; j < nonFrames.length; j++) {
      const a = positions[nonFrames[i].id];
      const b = positions[nonFrames[j].id];
      assert.equal(
        boxesOverlap(a, b),
        false,
        `Non-frame nodes ${nonFrames[i].id} and ${nonFrames[j].id} overlap: ${JSON.stringify(a)} vs ${JSON.stringify(b)}`
      );
    }
  }

  // 2. No two frames may overlap
  for (let i = 0; i < frames.length; i++) {
    for (let j = i + 1; j < frames.length; j++) {
      const a = positions[frames[i].id];
      const b = positions[frames[j].id];
      assert.equal(
        boxesOverlap(a, b),
        false,
        `Frames ${frames[i].id} and ${frames[j].id} overlap: ${JSON.stringify(a)} vs ${JSON.stringify(b)}`
      );
    }
  }

  // 3. Every non-frame node overlapping a frame must be strictly contained by that frame
  for (const frame of frames) {
    const fBox = positions[frame.id];
    for (const node of nonFrames) {
      const nBox = positions[node.id];
      if (boxesOverlap(fBox, nBox)) {
        assert.equal(
          boxContains(fBox, nBox),
          true,
          `Node ${node.id} partially overlaps frame ${frame.id}`
        );
      }
    }
  }

  // 4. Every goal group's members must be strictly inside its goal frame bounds
  for (const group of goalGroups) {
    const members = [group.goalId, ...group.podColumns.flat(), ...group.dockedDiffIds];
    for (const id of members) {
      const box = positions[id];
      assert.equal(
        boxContains(group.bounds, box),
        true,
        `Goal member ${id} is outside goal group ${group.goalId}`
      );
    }
  }
}

describe('layoutBoard — dependency columns & diff docking', () => {
  it('orders pods left-to-right by dependsOn depth (Mateo -> David/Ada -> Maya) and stacks siblings vertically', () => {
    const frame = makeFrame('frame-g1', 'Workstream: Responsive Tidy', {
      createdBy: 'orchestrator',
      x: 400,
      y: 40,
      width: 900,
      height: 600,
    });
    const goal = makeGoal(
      'goal-1',
      'Responsive Tidy',
      ['agent-mateo', 'agent-david', 'agent-ada', 'agent-maya'],
      50,
      50
    );
    const mateo = makeAgent('agent-mateo', 'Mateo', { x: 420, y: 120 });
    const david = makeAgent('agent-david', 'David', { x: 420, y: 120 });
    const ada = makeAgent('agent-ada', 'Ada', { x: 420, y: 120 });
    const maya = makeAgent('agent-maya', 'Maya', { x: 420, y: 120 });

    const edges: CanvasEdge[] = [
      { id: 'e1', sourceId: 'goal-1', targetId: 'agent-mateo', kind: 'dependency' },
      { id: 'e2', sourceId: 'agent-mateo', targetId: 'agent-david', kind: 'dependency' },
      { id: 'e3', sourceId: 'agent-mateo', targetId: 'agent-ada', kind: 'dependency' },
      { id: 'e4', sourceId: 'agent-david', targetId: 'agent-maya', kind: 'dependency' },
      { id: 'e5', sourceId: 'agent-ada', targetId: 'agent-maya', kind: 'dependency' },
    ];

    const nodes: CanvasNode[] = [frame, goal, mateo, david, ada, maya];
    const result = layoutBoard(nodes, { width: 1600, height: 900, zoom: 1 }, { edges });

    assertNoOverlaps(nodes, result.positions, result.goalGroups);

    const gBox = result.positions['goal-1'];
    const mateoBox = result.positions['agent-mateo'];
    const davidBox = result.positions['agent-david'];
    const adaBox = result.positions['agent-ada'];
    const mayaBox = result.positions['agent-maya'];
    const frameBox = result.positions['frame-g1'];

    // Columns strictly ordered left-to-right: Goal < Mateo < David & Ada < Maya
    assert.ok(gBox.x + gBox.width < mateoBox.x, 'Mateo should be to the right of Goal');
    assert.ok(mateoBox.x + mateoBox.width < davidBox.x, 'David should be to the right of Mateo');
    assert.equal(davidBox.x, adaBox.x, 'Siblings David and Ada should share the same column X');
    assert.ok(davidBox.x + davidBox.width < mayaBox.x, 'Maya should be to the right of David/Ada');

    // Siblings stacked vertically with exact rowGap
    const [topSib, botSib] = davidBox.y < adaBox.y ? [davidBox, adaBox] : [adaBox, davidBox];
    assert.equal(botSib.y, topSib.y + topSib.height + DEFAULT_SPACING.rowGap);

    // Goal frame wraps Goal + all pods
    assert.ok(boxContains(frameBox, gBox));
    assert.ok(boxContains(frameBox, mateoBox));
    assert.ok(boxContains(frameBox, davidBox));
    assert.ok(boxContains(frameBox, adaBox));
    assert.ok(boxContains(frameBox, mayaBox));

    // Reported podColumns match depths
    assert.equal(result.goalGroups.length, 1);
    assert.deepEqual(result.goalGroups[0].podColumns[0], ['agent-mateo']);
    assert.deepEqual(new Set(result.goalGroups[0].podColumns[1]), new Set(['agent-david', 'agent-ada']));
    assert.deepEqual(result.goalGroups[0].podColumns[2], ['agent-maya']);
  });

  it('supports inline dependsOn on pods when edges are not passed', () => {
    const goal = makeGoal('g-inline', 'Inline Deps', ['p-1', 'p-2', 'p-3']);
    const p1 = makeAgent('p-1', 'Mateo');
    const p2 = makeAgent('p-2', 'Ada', { dependsOn: ['Mateo'] });
    const p3 = makeAgent('p-3', 'Maya', { dependsOn: ['p-2'] });

    const result = layoutBoard([goal, p1, p2, p3], { width: 1400, height: 900, zoom: 1 });
    assertNoOverlaps([goal, p1, p2, p3], result.positions, result.goalGroups);

    assert.ok(result.positions['p-1'].x < result.positions['p-2'].x);
    assert.ok(result.positions['p-2'].x < result.positions['p-3'].x);
  });

  it('docks one or more diff nodes immediately to the right of their owning pod and orders diff-gated dependents after them', () => {
    const goal = makeGoal('g-diff', 'Diff Goal', ['pod-a', 'pod-b', 'pod-c']);
    const frame = makeFrame('f-diff', 'Workstream: Diff Goal', {
      createdBy: 'orchestrator',
      x: 0,
      y: 0,
      width: 500,
      height: 500,
    });
    const podA = makeAgent('pod-a', 'Ada', { x: 20, y: 20 });
    const podB = makeAgent('pod-b', 'David', { x: 20, y: 20 });
    const podC = makeAgent('pod-c', 'Maya', { x: 20, y: 20 });
    const diff1 = makeDiff('diff-1', 'src/a.ts', { sourceAgentId: 'pod-a', authorAgent: 'Ada' });
    const diff2 = makeDiff('diff-2', 'src/b.ts', { sourceAgentId: 'pod-a', authorAgent: 'Ada' });

    const edges: CanvasEdge[] = [
      { id: 'ed1', sourceId: 'pod-a', targetId: 'diff-1', kind: 'produces' },
      { id: 'ed2', sourceId: 'pod-a', targetId: 'diff-2', kind: 'produces' },
      { id: 'ed3', sourceId: 'diff-1', targetId: 'pod-c', kind: 'dependency' },
    ];

    const nodes: CanvasNode[] = [frame, goal, podA, podB, podC, diff1, diff2];
    const result = layoutBoard(nodes, { width: 1800, height: 1000, zoom: 1 }, { edges });

    assertNoOverlaps(nodes, result.positions, result.goalGroups);

    const aBox = result.positions['pod-a'];
    const d1Box = result.positions['diff-1'];
    const d2Box = result.positions['diff-2'];
    const cBox = result.positions['pod-c'];

    // Both diffs docked right next to podA
    assert.equal(d1Box.x, aBox.x + aBox.width + DEFAULT_SPACING.diffDockGap);
    assert.equal(d2Box.x, aBox.x + aBox.width + DEFAULT_SPACING.diffDockGap);
    assert.equal(d2Box.y, d1Box.y + d1Box.height + DEFAULT_SPACING.diffStackGap);

    // podC depends on diff-1 (owned by pod-a), so it is placed strictly to the right of docked diffs
    assert.ok(cBox.x >= d1Box.x + d1Box.width + DEFAULT_SPACING.columnGap);
  });

  it('handles cyclic dependency graphs deterministically without infinite loops or overlaps', () => {
    const goal = makeGoal('g-cycle', 'Cycle Test', ['a', 'b', 'c']);
    const a = makeAgent('a', 'A');
    const b = makeAgent('b', 'B');
    const c = makeAgent('c', 'C');
    const edges: CanvasEdge[] = [
      { id: 'c1', sourceId: 'a', targetId: 'b', kind: 'dependency' },
      { id: 'c2', sourceId: 'b', targetId: 'c', kind: 'dependency' },
      { id: 'c3', sourceId: 'c', targetId: 'a', kind: 'dependency' },
    ];
    const nodes: CanvasNode[] = [goal, a, b, c];
    const res1 = layoutBoard(nodes, { width: 1400, height: 900, zoom: 1 }, { edges });
    const res2 = layoutBoard(nodes, { width: 1400, height: 900, zoom: 1 }, { edges });

    assertNoOverlaps(nodes, res1.positions, res1.goalGroups);
    assert.deepEqual(res1.positions, res2.positions);
  });
});

describe('layoutBoard — standalone region, user frames & presets', () => {
  it('places standalone pods, stickies, memories, and operator user frames in a separate packed grid region below goals', () => {
    const goalFrame = makeFrame('f-goal', 'Workstream: Auth', {
      createdBy: 'orchestrator',
      x: 10,
      y: 10,
      width: 500,
      height: 400,
    });
    const goal = makeGoal('g-auth', 'Auth', ['p-auth'], 20, 20);
    const goalPod = makeAgent('p-auth', 'Ada', { x: 30, y: 30 });

    const userFrame = makeFrame('f-user', 'My Scratchpad', {
      createdBy: 'operator',
      x: 20,
      y: 20,
      width: 420,
      height: 360,
    });
    const insideSticky = makeSticky('sticky-in', 'Inside user frame', 60, 100);
    const looseSticky1 = makeSticky('sticky-1', 'Note 1', 1200, 1200);
    const looseSticky2 = makeSticky('sticky-2', 'Note 2', 1200, 1200);
    const standalonePod = makeAgent('pod-solo', 'Solo', { x: 1200, y: 1200 });
    const standaloneDiff = makeDiff('diff-solo', 'solo.ts', {
      sourceAgentId: 'pod-solo',
      x: 80,
      y: 120, // Even if dragged onto userFrame, it should dock to pod-solo!
    });
    const memory = makeMemory('mem-1', 'Shared Memory', 1200, 1200);

    const nodes: CanvasNode[] = [
      goalFrame,
      goal,
      goalPod,
      userFrame,
      insideSticky,
      looseSticky1,
      looseSticky2,
      standalonePod,
      standaloneDiff,
      memory,
    ];

    const result = layoutBoard(nodes, { width: 1400, height: 900, zoom: 1 });
    assertNoOverlaps(nodes, result.positions, result.goalGroups);

    const gfBox = result.positions['f-goal'];
    const ufBox = result.positions['f-user'];
    const goalBottom = gfBox.y + gfBox.height;

    // Operator frame must NOT be hijacked as a goal frame
    assert.equal(result.goalGroups[0].frameId, 'f-goal');

    // All standalone region items sit strictly below the goal region
    for (const id of ['f-user', 'sticky-in', 'sticky-1', 'sticky-2', 'pod-solo', 'diff-solo', 'mem-1']) {
      assert.ok(
        result.positions[id].y >= goalBottom + DEFAULT_SPACING.sectionGap,
        `Standalone node ${id} should be placed below goal region`
      );
    }

    // Sticky inside user frame remains inside user frame
    assert.ok(boxContains(ufBox, result.positions['sticky-in']));

    // Standalone diff is docked right of standalone pod
    const soloBox = result.positions['pod-solo'];
    const soloDiffBox = result.positions['diff-solo'];
    assert.equal(soloDiffBox.x, soloBox.x + soloBox.width + DEFAULT_SPACING.diffDockGap);
    assert.equal(soloDiffBox.y, soloBox.y);
  });

  it('lays out multi-frame preset-style boards cleanly with zero overlaps and idempotency', () => {
    const presetLikeBoard: Board = {
      id: 'board-preset-like',
      name: 'Checkout v2 API Migration',
      subtitle: 'Preset topology',
      activeTeamId: 'team-fullstack',
      mountedDirectories: [],
      viewport: { x: 46, y: 38, zoom: 0.78 },
      simulationRunning: true,
      updatedAt: 'Just now',
      inboxItems: [],
      activities: [],
      chatMessages: [],
      nodes: [
        makeFrame('f-eng-1', 'Goal & Guardrails', { x: 60, y: 60, width: 420, height: 610 }),
        makeFrame('f-eng-2', 'Implementation Pods', { x: 530, y: 60, width: 440, height: 750 }),
        makeFrame('f-eng-3', 'Diff Review & QA Gate', { x: 1020, y: 60, width: 460, height: 750 }),
        makeGoal('goal-eng-1', 'Migrate Checkout', ['agent-atlas', 'agent-nova', 'agent-vera'], 92, 132),
        makeMemory('mem-eng-1', 'Shared Team Memory', 92, 398),
        makeAgent('agent-atlas', 'Atlas', { x: 564, y: 132, width: 372, height: 252 }),
        makeAgent('agent-nova', 'Nova', { x: 564, y: 414, width: 372, height: 252 }),
        makeDiff('diff-eng-1', 'src/payments/retryPolicy.ts', {
          sourceAgentId: 'agent-atlas',
          authorAgent: 'Atlas',
          x: 1054,
          y: 132,
          width: 392,
          height: 326,
        }),
        makeAgent('agent-vera', 'Vera', { x: 1054, y: 492, width: 392, height: 220 }),
        makeSticky('sticky-eng-1', 'Verify mobile Safari sheet', 110, 706),
      ],
      edges: [
        { id: 'e-eng-1', sourceId: 'goal-eng-1', targetId: 'agent-atlas', kind: 'dependency' },
        { id: 'e-eng-2', sourceId: 'goal-eng-1', targetId: 'agent-nova', kind: 'dependency' },
        { id: 'e-eng-3', sourceId: 'agent-atlas', targetId: 'diff-eng-1', kind: 'produces' },
        { id: 'e-eng-4', sourceId: 'diff-eng-1', targetId: 'agent-vera', kind: 'dependency' },
        { id: 'e-eng-5', sourceId: 'agent-nova', targetId: 'agent-vera', kind: 'dependency' },
      ],
    };

    const first = layoutBoard(
      presetLikeBoard.nodes,
      { width: 1280, height: 800, zoom: presetLikeBoard.viewport.zoom },
      { edges: presetLikeBoard.edges }
    );
    assertNoOverlaps(presetLikeBoard.nodes, first.positions, first.goalGroups);

    // Atlas & Nova are roots (col 0), diff-eng-1 docks right of Atlas, Vera is downstream (col 1)
    assert.equal(first.positions['agent-atlas'].x, first.positions['agent-nova'].x);
    assert.equal(
      first.positions['diff-eng-1'].x,
      first.positions['agent-atlas'].x + first.positions['agent-atlas'].width + DEFAULT_SPACING.diffDockGap
    );
    assert.ok(
      first.positions['agent-vera'].x >=
        first.positions['diff-eng-1'].x + first.positions['diff-eng-1'].width + DEFAULT_SPACING.columnGap
    );

    // Re-running on already-tidied board must be idempotent
    const tidiedBoard = applyLayoutPositionsToBoard(
      presetLikeBoard,
      first.positions,
      first.fitViewport
    );
    const second = layoutBoard(
      tidiedBoard.nodes,
      { width: 1280, height: 800, zoom: presetLikeBoard.viewport.zoom },
      { edges: tidiedBoard.edges }
    );
    assert.deepEqual(second.positions, first.positions);
  });
});

describe('layoutBoard — determinism & measured sizes', () => {
  it('produces identical output regardless of input node/edge ordering', () => {
    const nodes: CanvasNode[] = [
      makeFrame('f1', 'Workstream: Alpha', { createdBy: 'orchestrator', x: 10, y: 10 }),
      makeGoal('g1', 'Alpha', ['a1', 'a2', 'a3'], 500, 300),
      makeAgent('a1', 'Mateo', { x: 90, y: 90 }),
      makeAgent('a2', 'Ada', { x: 90, y: 90 }),
      makeAgent('a3', 'Maya', { x: 90, y: 90 }),
      makeDiff('d1', 'alpha.ts', { sourceAgentId: 'a2', x: 90, y: 90 }),
      makeSticky('s1', 'Remember tests', 700, 700),
      makeSticky('s2', 'Ship it', 700, 700),
    ];
    const edges: CanvasEdge[] = [
      { id: 'e1', sourceId: 'a1', targetId: 'a2', kind: 'dependency' },
      { id: 'e2', sourceId: 'a2', targetId: 'a3', kind: 'dependency' },
      { id: 'e3', sourceId: 'a2', targetId: 'd1', kind: 'produces' },
    ];

    const resA = layoutBoard(nodes, { width: 1440, height: 900, zoom: 0.9 }, { edges });
    const resB = layoutBoard(
      [...nodes].reverse(),
      { width: 1440, height: 900, zoom: 0.9 },
      { edges: [...edges].reverse() }
    );

    assert.deepEqual(resA.positions, resB.positions);
    assert.deepEqual(resA.fitViewport, resB.fitViewport);
    assert.deepEqual(resA.bounds, resB.bounds);
  });

  it('respects measuredSizes overrides when provided', () => {
    const goal = makeGoal('g-m', 'Measured', ['p-m1', 'p-m2']);
    const p1 = makeAgent('p-m1', 'Ada');
    const p2 = makeAgent('p-m2', 'Maya');
    const edges: CanvasEdge[] = [
      { id: 'em', sourceId: 'p-m1', targetId: 'p-m2', kind: 'dependency' },
    ];
    const measuredSizes = new Map([
      ['p-m1', { width: 520, height: 410 }],
      ['p-m2', { width: 460, height: 300 }],
    ]);

    const res = layoutBoard(
      [goal, p1, p2],
      { width: 1600, height: 900, zoom: 1 },
      { edges, measuredSizes }
    );

    assertNoOverlaps([goal, p1, p2], res.positions, res.goalGroups);
    assert.equal(res.positions['p-m1'].width, 520);
    assert.equal(res.positions['p-m1'].height, 410);
    assert.equal(res.positions['p-m2'].x, res.positions['p-m1'].x + 520 + DEFAULT_SPACING.columnGap);
  });

  it('handles empty boards gracefully', () => {
    const res = layoutBoard([], { width: 1200, height: 800, zoom: 1 });
    assert.deepEqual(res.positions, {});
    assert.equal(res.goalColumns, 0);
    assert.equal(res.goalGroups.length, 0);
    assert.ok(res.fitViewport.zoom > 0);
  });
});

describe('layoutBoard — responsive viewport & zoom wrapping', () => {
  function buildFourGoalBoard(): { nodes: CanvasNode[]; edges: CanvasEdge[] } {
    const nodes: CanvasNode[] = [];
    const edges: CanvasEdge[] = [];
    for (let i = 1; i <= 4; i++) {
      const fId = `frame-${i}`;
      const gId = `goal-${i}`;
      const pId = `pod-${i}`;
      nodes.push(
        makeFrame(fId, `Workstream: Goal ${i}`, {
          createdBy: 'orchestrator',
          x: i * 1000,
          y: 0,
          width: 600,
          height: 400,
        }),
        makeGoal(gId, `Goal ${i}`, [pId], i * 1000 + 20, 40),
        makeAgent(pId, `Agent${i}`, { x: i * 1000 + 40, y: 100 })
      );
      edges.push({ id: `eg-${i}`, sourceId: gId, targetId: pId, kind: 'dependency' });
    }
    return { nodes, edges };
  }

  it('wraps goal frames into 1 column on narrow viewports and multiple columns on wide viewports', () => {
    const { nodes, edges } = buildFourGoalBoard();

    const narrow = layoutBoard(nodes, { width: 640, height: 900, zoom: 1 }, { edges });
    const wide = layoutBoard(nodes, { width: 2800, height: 1200, zoom: 1 }, { edges });

    assertNoOverlaps(nodes, narrow.positions, narrow.goalGroups);
    assertNoOverlaps(nodes, wide.positions, wide.goalGroups);

    assert.equal(narrow.goalColumns, 1, 'Narrow viewport should stack goal frames in 1 column');
    assert.ok(wide.goalColumns >= 2, `Wide viewport should fit >=2 goal columns, got ${wide.goalColumns}`);

    // Narrow stacks vertically: all frames share X, strictly increasing Y
    for (let i = 1; i <= 4; i++) {
      assert.equal(narrow.positions[`frame-${i}`].x, DEFAULT_SPACING.originX);
    }
    assert.ok(narrow.positions['frame-1'].y < narrow.positions['frame-2'].y);
    assert.ok(narrow.positions['frame-2'].y < narrow.positions['frame-3'].y);
    assert.ok(narrow.positions['frame-3'].y < narrow.positions['frame-4'].y);

    // Wide places frame-2 beside frame-1 on row 0, and is wider & shorter overall
    assert.equal(wide.positions['frame-1'].y, wide.positions['frame-2'].y);
    assert.ok(wide.positions['frame-2'].x > wide.positions['frame-1'].x + wide.positions['frame-1'].width);
    assert.ok(wide.bounds.width > narrow.bounds.width);
    assert.ok(wide.bounds.height < narrow.bounds.height);
  });

  it('derives more columns when zoomed out than zoomed in at the same viewport width', () => {
    const widths = [900, 900, 900, 900];
    const zoomedIn = computeGoalColumns(widths, { width: 1280, height: 800, zoom: 1.2 });
    const zoomedOut = computeGoalColumns(widths, { width: 1280, height: 800, zoom: 0.45 });

    assert.equal(zoomedIn, 1);
    assert.ok(zoomedOut >= 2, `Expected >=2 columns when zoomed out, got ${zoomedOut}`);
  });

  it('computes fitViewport that keeps the laid-out board centered and within bounds', () => {
    const { nodes, edges } = buildFourGoalBoard();
    const vp = { width: 1280, height: 800, zoom: 1 };
    const res = layoutBoard(nodes, vp, { edges });

    assert.ok(res.fitViewport.zoom >= 0.28 && res.fitViewport.zoom <= 1.05);
    const projectedMinX = res.bounds.minX * res.fitViewport.zoom + res.fitViewport.x;
    const projectedMaxX = res.bounds.maxX * res.fitViewport.zoom + res.fitViewport.x;
    const center = (projectedMinX + projectedMaxX) / 2;
    assert.ok(
      Math.abs(center - vp.width / 2) <= 2,
      `Expected board horizontally centered near ${vp.width / 2}, got ${center}`
    );
  });
});
