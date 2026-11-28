import type { CanvasNode, ViewportState } from '../../types/board';
import type { NodeBox } from './layout';

export interface AnimateTidyParams {
  fromNodes: readonly CanvasNode[];
  toPositions: Readonly<Record<string, NodeBox>>;
  fromViewport: ViewportState;
  toViewport: ViewportState;
  durationMs?: number;
  onFrame: (positions: Record<string, NodeBox>, viewport: ViewportState) => void;
  onComplete?: () => void;
}

let activeCancel: (() => void) | null = null;

export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return false;
  }
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

export function easeOutCubic(t: number): number {
  const clamped = Math.min(1, Math.max(0, t));
  return 1 - Math.pow(1 - clamped, 3);
}

function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}

export function interpolateBox(from: NodeBox, to: NodeBox, t: number): NodeBox {
  return {
    x: Math.round(lerp(from.x, to.x, t) * 10) / 10,
    y: Math.round(lerp(from.y, to.y, t) * 10) / 10,
    width: Math.round(lerp(from.width, to.width, t) * 10) / 10,
    height: Math.round(lerp(from.height, to.height, t) * 10) / 10,
  };
}

export function interpolateViewport(
  from: ViewportState,
  to: ViewportState,
  t: number
): ViewportState {
  return {
    x: lerp(from.x, to.x, t),
    y: lerp(from.y, to.y, t),
    zoom: lerp(from.zoom, to.zoom, t),
  };
}

function hasMeaningfulDelta(
  fromBoxes: ReadonlyMap<string, NodeBox>,
  toPositions: Readonly<Record<string, NodeBox>>,
  fromViewport: ViewportState,
  toViewport: ViewportState
): boolean {
  if (
    Math.abs(fromViewport.x - toViewport.x) > 0.5 ||
    Math.abs(fromViewport.y - toViewport.y) > 0.5 ||
    Math.abs(fromViewport.zoom - toViewport.zoom) > 0.002
  ) {
    return true;
  }
  for (const [id, to] of Object.entries(toPositions)) {
    const from = fromBoxes.get(id);
    if (!from) return true;
    if (
      Math.abs(from.x - to.x) > 0.5 ||
      Math.abs(from.y - to.y) > 0.5 ||
      Math.abs(from.width - to.width) > 0.5 ||
      Math.abs(from.height - to.height) > 0.5
    ) {
      return true;
    }
  }
  return false;
}

export function cancelActiveTidyAnimation(): void {
  if (activeCancel) {
    const fn = activeCancel;
    activeCancel = null;
    fn();
  }
}

/**
 * Smoothly animates node boxes and viewport fit-to-view with cubic ease-out,
 * honoring `prefers-reduced-motion: reduce` and cancelling any prior transition.
 */
export function animateTidyTransition(params: AnimateTidyParams): () => void {
  cancelActiveTidyAnimation();

  const {
    fromNodes,
    toPositions,
    fromViewport,
    toViewport,
    durationMs = 300,
    onFrame,
    onComplete,
  } = params;

  const fromBoxes = new Map<string, NodeBox>();
  for (const n of fromNodes) {
    fromBoxes.set(n.id, { x: n.x, y: n.y, width: n.width, height: n.height });
  }

  const finalCopy: Record<string, NodeBox> = {};
  for (const [id, box] of Object.entries(toPositions)) {
    finalCopy[id] = { ...box };
  }

  const instant =
    prefersReducedMotion() ||
    durationMs <= 0 ||
    typeof requestAnimationFrame !== 'function' ||
    !hasMeaningfulDelta(fromBoxes, toPositions, fromViewport, toViewport);

  if (instant) {
    onFrame(finalCopy, { ...toViewport });
    onComplete?.();
    return () => {};
  }

  let rafId = 0;
  let cancelled = false;
  let startTime: number | null = null;

  const cancel = () => {
    if (cancelled) return;
    cancelled = true;
    if (rafId && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(rafId);
    }
  };
  activeCancel = cancel;

  const step = (now: number) => {
    if (cancelled) return;
    if (startTime === null) startTime = now;
    const elapsed = now - startTime;
    const rawT = Math.min(1, elapsed / durationMs);
    const eased = easeOutCubic(rawT);

    if (rawT >= 1) {
      if (activeCancel === cancel) activeCancel = null;
      onFrame(finalCopy, { ...toViewport });
      onComplete?.();
      return;
    }

    const framePositions: Record<string, NodeBox> = {};
    for (const [id, toBox] of Object.entries(toPositions)) {
      const fromBox = fromBoxes.get(id) ?? toBox;
      framePositions[id] = interpolateBox(fromBox, toBox, eased);
    }

    const frameViewport = interpolateViewport(fromViewport, toViewport, eased);
    onFrame(framePositions, frameViewport);
    rafId = requestAnimationFrame(step);
  };

  rafId = requestAnimationFrame(step);
  return cancel;
}
