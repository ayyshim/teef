import type { Board, CanvasNode, ViewportState } from '../../types/board';
import {
  applyLayoutPositionsToBoard,
  computeFitViewport,
  computeGoalColumns,
  DEFAULT_SPACING,
  layoutBoard,
  resolveNodeSize,
  type GoalGroupSummary,
  type LayoutBounds,
  type LayoutOptions,
  type LayoutResult,
  type LayoutSpacing,
  type NodeBox,
  type NodeSize,
  type TidyViewport,
} from './layout';
import {
  animateTidyTransition,
  cancelActiveTidyAnimation,
  easeOutCubic,
  interpolateBox,
  interpolateViewport,
  prefersReducedMotion,
  type AnimateTidyParams,
} from './animate';

export {
  animateTidyTransition,
  applyLayoutPositionsToBoard,
  cancelActiveTidyAnimation,
  computeFitViewport,
  computeGoalColumns,
  DEFAULT_SPACING,
  easeOutCubic,
  interpolateBox,
  interpolateViewport,
  layoutBoard,
  prefersReducedMotion,
  resolveNodeSize,
};
export type {
  AnimateTidyParams,
  GoalGroupSummary,
  LayoutBounds,
  LayoutOptions,
  LayoutResult,
  LayoutSpacing,
  NodeBox,
  NodeSize,
  TidyViewport,
};

/**
 * Reads live DOM bounding sizes for rendered canvas nodes when available
 * (converting screen pixels to world coordinates using the current zoom).
 */
export function measureDomNodeSizes(
  nodes: readonly CanvasNode[],
  zoom: number
): Map<string, NodeSize> {
  const sizes = new Map<string, NodeSize>();
  if (typeof document === 'undefined' || !Number.isFinite(zoom) || zoom <= 0) {
    return sizes;
  }

  for (const node of nodes) {
    if (node.type === 'frame') continue;
    const escapedId =
      typeof CSS !== 'undefined' && typeof CSS.escape === 'function'
        ? CSS.escape(node.id)
        : node.id.replace(/["\\]/g, '\\$&');
    const el = document.querySelector<HTMLElement>(`[data-node-id="${escapedId}"]`);
    if (!el) continue;
    const rect = el.getBoundingClientRect();
    const worldW = rect.width / zoom;
    const worldH = rect.height / zoom;
    if (Number.isFinite(worldW) && worldW > 0 && Number.isFinite(worldH) && worldH > 0) {
      sizes.set(node.id, { width: Math.round(worldW), height: Math.round(worldH) });
    }
  }

  return sizes;
}

export interface RunResponsiveTidyParams {
  board: Board;
  viewportSize?: { width: number; height: number };
  durationMs?: number;
  onRecordHistory?: (before: Board) => void;
  onApplyFrame: (positions: Record<string, NodeBox>, viewport: ViewportState) => void;
  onStart?: (boardId: string) => void;
  onComplete?: (boardId: string, finalNodes: CanvasNode[], result: LayoutResult) => void;
}

/**
 * End-to-end responsive Tidy orchestrator: measures nodes, computes the
 * deterministic viewport-aware layout, smoothly animates nodes + fit-to-view
 * (respecting prefers-reduced-motion), and notifies caller with final nodes.
 */
export function runResponsiveTidy(params: RunResponsiveTidyParams): LayoutResult {
  const {
    board,
    viewportSize,
    durationMs = 300,
    onRecordHistory,
    onApplyFrame,
    onStart,
    onComplete,
  } = params;

  const fallbackW = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const fallbackH = typeof window !== 'undefined' ? window.innerHeight : 800;
  const width =
    viewportSize && viewportSize.width > 0 ? viewportSize.width : fallbackW;
  const height =
    viewportSize && viewportSize.height > 0 ? viewportSize.height : fallbackH;
  const zoom = board.viewport?.zoom > 0 ? board.viewport.zoom : 1;

  const measuredSizes = measureDomNodeSizes(board.nodes, zoom);
  const result = layoutBoard(
    board.nodes,
    { width, height, zoom },
    {
      edges: board.edges,
      measuredSizes: measuredSizes.size > 0 ? measuredSizes : undefined,
    }
  );

  onRecordHistory?.(board);
  onStart?.(board.id);

  const finalBoard = applyLayoutPositionsToBoard(board, result.positions, result.fitViewport);

  animateTidyTransition({
    fromNodes: board.nodes,
    toPositions: result.positions,
    fromViewport: board.viewport,
    toViewport: result.fitViewport,
    durationMs,
    onFrame: onApplyFrame,
    onComplete: () => {
      onComplete?.(board.id, finalBoard.nodes, result);
    },
  });

  return result;
}
