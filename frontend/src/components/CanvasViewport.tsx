import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Copy, Flame, FolderGit2, Layers, Trash2, Users, X } from 'lucide-react';
import {
  AgentTeam,
  Board,
  CanvasEdge,
  CanvasNode,
  ClientDevice,
  FrameNode,
  FrameTone,
  MemoryEntry,
  PersonaProfile,
  Skill,
  StickyColor,
  ToolMode,
  ViewportState,
} from '../types/board';
import { isNodeInsideFrame } from '../engine/simulator';
import { FrameNodeView } from './nodes/FrameNodeView';
import { GoalNodeView } from './nodes/GoalNodeView';
import { AgentNodeView } from './nodes/AgentNodeView';
import { DiffNodeView } from './nodes/DiffNodeView';
import { MemoryNodeView } from './nodes/MemoryNodeView';
import { STICKY_SWATCHES, StickyNodeView } from './nodes/StickyNodeView';
import { AttachmentNodeView } from './nodes/AttachmentNodeView';
import { ImageNodeView } from './nodes/ImageNodeView';
import { isOperatorEditableType } from '../lib/imageNode';
import { MemberAvatar } from './MemberAvatar';

interface CanvasViewportProps {
  board: Board;
  activeTeam: AgentTeam | undefined;
  personas: PersonaProfile[];
  skills: Skill[];
  devices: ClientDevice[];
  activeTool: ToolMode;
  selectedIds: string[];
  focusedNodeId: string | null;
  snapToGrid: boolean;
  showHeatmap: boolean;
  onToggleHeatmap: () => void;
  onSelectIds: (ids: string[]) => void;
  onSetTool: (tool: ToolMode) => void;
  onSetViewport: (updater: ViewportState | ((v: ViewportState) => ViewportState)) => void;
  onAddOperatorNodeAt: (type: 'sticky' | 'frame' | 'memory', x: number, y: number) => string;
  onBeginDrag: () => void;
  onMoveNodesBy: (ids: string[], dx: number, dy: number, snap: boolean) => void;
  onCommitDrag: () => void;
  onResizeFrame: (frameId: string, w: number, h: number) => void;
  onUpdateNode: <T extends CanvasNode>(id: string, patch: Partial<T>, record?: boolean) => void;
  onDeleteNodes: (ids: string[]) => void;
  onDuplicateNodes: (ids: string[]) => string[];
  onBringToFront: (ids: string[]) => void;
  onSetStickyColor: (ids: string[], color: StickyColor) => void;
  onSteerGoalInChat: (seedText: string) => void;
  onCloseGoal: (goalId: string) => void;
  onFocusNode: (nodeId: string) => void;
  onOpenGateForNode: (nodeId: string) => void;
  onInspectAgent: (agentId: string) => void;
  onApproveDiff: (diffId: string) => void;
  onRequestDiffChanges: (diffId: string, note?: string) => void;
  onAddDiffComment: (diffId: string, text: string, lineNumber?: number) => void;
  onResolveDiffComment: (diffId: string, commentId: string) => void;
  onInspectDiff: (diffId: string) => void;
  onAddMemoryEntry: (nodeId: string, text: string, category: MemoryEntry['category']) => void;
  onRemoveMemoryEntry: (nodeId: string, entryId: string) => void;
  onOpenStudioTab: (tab: 'teams' | 'library' | 'devices') => void;
  onCanvasSizeChange: (w: number, h: number) => void;
}

const OPERATOR_CREATE_TOOLS: Set<ToolMode> = new Set(['sticky', 'frame', 'memory']);

function computeEdgeCurve(src: CanvasNode, dst: CanvasNode) {
  const srcCenterX = src.x + src.width / 2;
  const dstCenterX = dst.x + dst.width / 2;
  const goRight = dstCenterX >= srcCenterX - 40;

  const x1 = goRight ? src.x + src.width : src.x;
  const y1 = src.y + src.height / 2;
  const x2 = goRight ? dst.x : dst.x + dst.width;
  const y2 = dst.y + dst.height / 2;

  const dx = Math.max(60, Math.abs(x2 - x1) * 0.45);
  const cx1 = goRight ? x1 + dx : x1 - dx;
  const cx2 = goRight ? x2 - dx : x2 + dx;

  const path = `M ${x1} ${y1} C ${cx1} ${y1}, ${cx2} ${y2}, ${x2} ${y2}`;
  const midX = (x1 + x2) / 2;
  const midY = (y1 + y2) / 2;

  return { path, midX, midY };
}

export const CanvasViewport: React.FC<CanvasViewportProps> = ({
  board,
  activeTeam,
  personas,
  skills,
  devices,
  activeTool,
  selectedIds,
  focusedNodeId,
  snapToGrid,
  showHeatmap,
  onToggleHeatmap,
  onSelectIds,
  onSetTool,
  onSetViewport,
  onAddOperatorNodeAt,
  onBeginDrag,
  onMoveNodesBy,
  onCommitDrag,
  onResizeFrame,
  onUpdateNode,
  onDeleteNodes,
  onDuplicateNodes,
  onBringToFront,
  onSetStickyColor,
  onSteerGoalInChat,
  onCloseGoal,
  onFocusNode,
  onOpenGateForNode,
  onInspectAgent,
  onApproveDiff,
  onRequestDiffChanges,
  onAddDiffComment,
  onResolveDiffComment,
  onInspectDiff,
  onAddMemoryEntry,
  onRemoveMemoryEntry,
  onOpenStudioTab,
  onCanvasSizeChange,
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const [spacePressed, setSpacePressed] = useState(false);
  const [hoveredEdgeId, setHoveredEdgeId] = useState<string | null>(null);

  const panStateRef = useRef<{
    startClientX: number;
    startClientY: number;
    origX: number;
    origY: number;
  } | null>(null);

  const pendingPanRef = useRef<{ x: number; y: number }>({ x: 0, y: 0 });
  const panRafRef = useRef<number | null>(null);

  const cancelWheelPan = useCallback(() => {
    pendingPanRef.current.x = 0;
    pendingPanRef.current.y = 0;
    if (panRafRef.current !== null) {
      window.cancelAnimationFrame(panRafRef.current);
      panRafRef.current = null;
    }
  }, []);

  const dragNodeRef = useRef<{
    ids: string[];
    startClientX: number;
    startClientY: number;
    moved: boolean;
  } | null>(null);

  const resizeFrameRef = useRef<{
    frameId: string;
    startClientX: number;
    startClientY: number;
    origW: number;
    origH: number;
  } | null>(null);

  const [marquee, setMarquee] = useState<{
    startX: number;
    startY: number;
    curX: number;
    curY: number;
  } | null>(null);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const notify = () => onCanvasSizeChange(el.clientWidth, el.clientHeight);
    notify();
    const ro = new ResizeObserver(notify);
    ro.observe(el);
    return () => ro.disconnect();
  }, [onCanvasSizeChange]);

  useEffect(() => {
    const down = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.isContentEditable)
      ) {
        return;
      }
      if (e.code === 'Space' && !e.repeat) {
        e.preventDefault();
        setSpacePressed(true);
      }
    };
    const up = (e: KeyboardEvent) => {
      if (e.code === 'Space') setSpacePressed(false);
    };
    window.addEventListener('keydown', down);
    window.addEventListener('keyup', up);
    return () => {
      window.removeEventListener('keydown', down);
      window.removeEventListener('keyup', up);
    };
  }, []);

  const screenToWorld = useCallback(
    (clientX: number, clientY: number) => {
      const rect = containerRef.current?.getBoundingClientRect();
      if (!rect) return { x: 0, y: 0 };
      const sx = clientX - rect.left;
      const sy = clientY - rect.top;
      return {
        x: (sx - board.viewport.x) / board.viewport.zoom,
        y: (sy - board.viewport.y) / board.viewport.zoom,
      };
    },
    [board.viewport]
  );

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const findScrollableAncestor = (
      target: HTMLElement | null,
      dx: number,
      dy: number
    ): HTMLElement | null => {
      let cur: HTMLElement | null = target;
      while (cur && cur !== el) {
        const style = window.getComputedStyle(cur);
        const canScrollY =
          (style.overflowY === 'auto' || style.overflowY === 'scroll') &&
          cur.scrollHeight > cur.clientHeight + 1;
        if (canScrollY && dy !== 0) {
          const atTop = cur.scrollTop <= 1;
          const atBottom = cur.scrollTop + cur.clientHeight >= cur.scrollHeight - 1;
          if ((dy < 0 && !atTop) || (dy > 0 && !atBottom)) return cur;
        }
        const canScrollX =
          (style.overflowX === 'auto' || style.overflowX === 'scroll') &&
          cur.scrollWidth > cur.clientWidth + 1;
        if (canScrollX && dx !== 0) {
          const atLeft = cur.scrollLeft <= 1;
          const atRight = cur.scrollLeft + cur.clientWidth >= cur.scrollWidth - 1;
          if ((dx < 0 && !atLeft) || (dx > 0 && !atRight)) return cur;
        }
        cur = cur.parentElement;
      }
      return null;
    };

    const schedulePanFlush = () => {
      if (panRafRef.current !== null) return;
      const step = () => {
        const pending = pendingPanRef.current;
        const doneX = Math.abs(pending.x) < 0.4;
        const doneY = Math.abs(pending.y) < 0.4;
        const stepX = doneX ? pending.x : pending.x * 0.42;
        const stepY = doneY ? pending.y : pending.y * 0.42;
        pending.x -= stepX;
        pending.y -= stepY;

        if (stepX !== 0 || stepY !== 0) {
          onSetViewport((vp) => ({
            ...vp,
            x: vp.x + stepX,
            y: vp.y + stepY,
          }));
        }

        if (Math.abs(pending.x) >= 0.4 || Math.abs(pending.y) >= 0.4) {
          panRafRef.current = window.requestAnimationFrame(step);
        } else {
          pending.x = 0;
          pending.y = 0;
          panRafRef.current = null;
        }
      };
      panRafRef.current = window.requestAnimationFrame(step);
    };

    const handleNativeWheel = (e: WheelEvent) => {
      let deltaX = e.deltaX;
      let deltaY = e.deltaY;
      if (e.deltaMode === 1) {
        deltaX *= 20;
        deltaY *= 20;
      } else if (e.deltaMode === 2) {
        deltaX *= el.clientHeight;
        deltaY *= el.clientHeight;
      }

      if (!e.ctrlKey && !e.metaKey) {
        const scrollable = findScrollableAncestor(e.target as HTMLElement | null, deltaX, deltaY);
        if (scrollable) return;
      }

      e.preventDefault();

      if (e.ctrlKey || e.metaKey) {
        cancelWheelPan();
        const rect = el.getBoundingClientRect();
        const pointerX = e.clientX - rect.left;
        const pointerY = e.clientY - rect.top;
        const clamped = Math.max(-140, Math.min(140, deltaY));
        const sensitivity = e.ctrlKey && Math.abs(deltaY) < 40 ? 0.01 : 0.0025;
        const factor = Math.exp(-clamped * sensitivity);

        onSetViewport((vp) => {
          const nextZoom = Math.min(2.2, Math.max(0.32, vp.zoom * factor));
          const worldX = (pointerX - vp.x) / vp.zoom;
          const worldY = (pointerY - vp.y) / vp.zoom;
          return {
            zoom: nextZoom,
            x: pointerX - worldX * nextZoom,
            y: pointerY - worldY * nextZoom,
          };
        });
        return;
      }

      const panDx = e.shiftKey && deltaX === 0 ? -deltaY : -deltaX;
      const panDy = e.shiftKey && deltaX === 0 ? 0 : -deltaY;

      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
        onSetViewport((vp) => ({
          ...vp,
          x: vp.x + panDx,
          y: vp.y + panDy,
        }));
        return;
      }

      pendingPanRef.current.x += panDx;
      pendingPanRef.current.y += panDy;
      schedulePanFlush();
    };

    el.addEventListener('wheel', handleNativeWheel, { passive: false });
    return () => {
      el.removeEventListener('wheel', handleNativeWheel);
      cancelWheelPan();
    };
  }, [cancelWheelPan, onSetViewport]);

  const isPanMode = activeTool === 'hand' || spacePressed;

  const handleCanvasPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    cancelWheelPan();
    if (e.button === 1 || isPanMode) {
      e.preventDefault();
      panStateRef.current = {
        startClientX: e.clientX,
        startClientY: e.clientY,
        origX: board.viewport.x,
        origY: board.viewport.y,
      };
      e.currentTarget.setPointerCapture(e.pointerId);
      return;
    }

    if (e.button !== 0) return;

    const world = screenToWorld(e.clientX, e.clientY);

    if (OPERATOR_CREATE_TOOLS.has(activeTool)) {
      const createdId = onAddOperatorNodeAt(
        activeTool as 'sticky' | 'frame' | 'memory',
        world.x - 160,
        world.y - 100
      );
      onSelectIds([createdId]);
      onSetTool('select');
      return;
    }

    onSelectIds([]);
    setMarquee({
      startX: world.x,
      startY: world.y,
      curX: world.x,
      curY: world.y,
    });
    e.currentTarget.setPointerCapture(e.pointerId);
  };

  const handleCanvasPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const pan = panStateRef.current;
    if (pan) {
      const nextX = pan.origX + (e.clientX - pan.startClientX);
      const nextY = pan.origY + (e.clientY - pan.startClientY);
      onSetViewport((vp) => ({
        ...vp,
        x: nextX,
        y: nextY,
      }));
      return;
    }

    if (resizeFrameRef.current) {
      const dx = (e.clientX - resizeFrameRef.current.startClientX) / board.viewport.zoom;
      const dy = (e.clientY - resizeFrameRef.current.startClientY) / board.viewport.zoom;
      onResizeFrame(
        resizeFrameRef.current.frameId,
        resizeFrameRef.current.origW + dx,
        resizeFrameRef.current.origH + dy
      );
      return;
    }

    if (dragNodeRef.current) {
      const dx = (e.clientX - dragNodeRef.current.startClientX) / board.viewport.zoom;
      const dy = (e.clientY - dragNodeRef.current.startClientY) / board.viewport.zoom;
      if (!dragNodeRef.current.moved && (Math.abs(dx) > 1.5 || Math.abs(dy) > 1.5)) {
        dragNodeRef.current.moved = true;
        onBeginDrag();
      }
      if (dragNodeRef.current.moved) {
        onMoveNodesBy(dragNodeRef.current.ids, dx, dy, snapToGrid);
      }
      return;
    }

    if (marquee) {
      const world = screenToWorld(e.clientX, e.clientY);
      setMarquee((m) => (m ? { ...m, curX: world.x, curY: world.y } : null));
    }
  };

  const handleCanvasPointerUp = () => {
    if (panStateRef.current) {
      panStateRef.current = null;
      return;
    }

    if (resizeFrameRef.current) {
      resizeFrameRef.current = null;
      onCommitDrag();
      return;
    }

    if (dragNodeRef.current) {
      if (dragNodeRef.current.moved) onCommitDrag();
      dragNodeRef.current = null;
      return;
    }

    if (marquee) {
      const minX = Math.min(marquee.startX, marquee.curX);
      const maxX = Math.max(marquee.startX, marquee.curX);
      const minY = Math.min(marquee.startY, marquee.curY);
      const maxY = Math.max(marquee.startY, marquee.curY);
      if (maxX - minX > 8 || maxY - minY > 8) {
        const hitIds = board.nodes
          .filter(
            (n) =>
              n.type !== 'frame' &&
              n.x + n.width >= minX &&
              n.x <= maxX &&
              n.y + n.height >= minY &&
              n.y <= maxY
          )
          .map((n) => n.id);
        onSelectIds(hitIds);
      }
      setMarquee(null);
    }
  };

  const handleNodePointerDown = (e: React.PointerEvent, node: CanvasNode) => {
    if (e.button === 1 || isPanMode) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest('input, textarea, [contenteditable="true"]')) {
      e.stopPropagation();
      return;
    }
    e.stopPropagation();

    let nextSelected: string[];
    if (e.shiftKey) {
      nextSelected = selectedIds.includes(node.id)
        ? selectedIds.filter((id) => id !== node.id)
        : [...selectedIds, node.id];
    } else if (selectedIds.includes(node.id)) {
      nextSelected = selectedIds;
    } else {
      nextSelected = [node.id];
    }

    onSelectIds(nextSelected);
    dragNodeRef.current = {
      ids: nextSelected,
      startClientX: e.clientX,
      startClientY: e.clientY,
      moved: false,
    };
  };

  const nodeMap = useMemo(
    () => new Map(board.nodes.map((n) => [n.id, n])),
    [board.nodes]
  );

  const deviceNameById = useMemo(() => new Map(devices.map((d) => [d.id, d.name])), [devices]);

  const frameChildCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const node of board.nodes) {
      if (node.type === 'frame') {
        const count = board.nodes.filter((c) => isNodeInsideFrame(c, node)).length;
        counts.set(node.id, count);
      }
    }
    return counts;
  }, [board.nodes]);

  const selectedNodes = useMemo(
    () => board.nodes.filter((n) => selectedIds.includes(n.id)),
    [board.nodes, selectedIds]
  );

  const selectionToolbarPos = useMemo(() => {
    if (selectedNodes.length === 0) return null;
    const minX = Math.min(...selectedNodes.map((n) => n.x));
    const maxX = Math.max(...selectedNodes.map((n) => n.x + n.width));
    const minY = Math.min(...selectedNodes.map((n) => n.y));
    const centerX = ((minX + maxX) / 2) * board.viewport.zoom + board.viewport.x;
    const topY = minY * board.viewport.zoom + board.viewport.y - 48;
    return { x: centerX, y: Math.max(12, topY) };
  }, [selectedNodes, board.viewport]);

  const allSelectedAreStickies =
    selectedNodes.length > 0 && selectedNodes.every((n) => n.type === 'sticky');
  const allSelectedAreOperatorEditable =
    selectedNodes.length > 0 &&
    selectedNodes.every((n) => isOperatorEditableType(n.type));
  const singleSelectedFrame =
    selectedNodes.length === 1 && selectedNodes[0].type === 'frame'
      ? (selectedNodes[0] as FrameNode)
      : null;

  const sortedNodes = useMemo(
    () =>
      [...board.nodes].sort((a, b) => {
        if (a.type === 'frame' && b.type !== 'frame') return -1;
        if (a.type !== 'frame' && b.type === 'frame') return 1;
        return a.zIndex - b.zIndex;
      }),
    [board.nodes]
  );

  const teamMembers = activeTeam?.members ?? [];

  const mountedCount = board.mountedDirectories?.length ?? 0;
  const onlineDeviceCount = devices.filter((d) => d.status !== 'offline').length;

  // Spatial Flow Heatmap nodes & metrics
  const heatmapPoints = useMemo(() => {
    const points: {
      nodeId: string;
      label: string;
      cx: number;
      cy: number;
      radius: number;
      heat: number;
      tier: 'bottleneck' | 'hot' | 'active' | 'cool';
      reason: string;
    }[] = [];

    for (const node of board.nodes) {
      if (node.type === 'agent') {
        const cx = node.x + node.width / 2;
        const cy = node.y + node.height / 2;
        const base = Math.min(0.35, (node.elapsedSeconds / 240) * 0.25 + node.filesTouched * 0.03);
        if (node.status === 'error') {
          points.push({
            nodeId: node.id,
            label: node.persona,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.9,
            heat: 1,
            tier: 'bottleneck',
            reason: node.errorMessage || 'Execution error encountered',
          });
        } else if (node.status === 'stuck') {
          points.push({
            nodeId: node.id,
            label: node.persona,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.88,
            heat: 0.95,
            tier: 'bottleneck',
            reason: node.waitingOn || 'Agent appears stuck (no output)',
          });
        } else if ((node.status === 'needs_you' || node.status === 'waiting_human')) {
          points.push({
            nodeId: node.id,
            label: node.persona,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.88,
            heat: Math.min(1, 0.92 + base),
            tier: 'bottleneck',
            reason: node.waitingOn || 'Waiting on approval gate',
          });
        } else if (node.status === 'revising') {
          points.push({
            nodeId: node.id,
            label: node.persona,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.82,
            heat: Math.min(1, 0.8 + base),
            tier: 'hot',
            reason: 'High churn · mid-flight revision',
          });
        } else if (node.status === 'running') {
          points.push({
            nodeId: node.id,
            label: node.persona,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.74,
            heat: Math.min(0.85, 0.62 + base),
            tier: 'active',
            reason: `${node.cliRuntime || 'Agent'} actively executing`,
          });
        } else if (node.status === 'done') {
          points.push({
            nodeId: node.id,
            label: node.persona,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.56,
            heat: 0.34,
            tier: 'cool',
            reason: 'Verified & complete',
          });
        }
      } else if (node.type === 'diff') {
        const cx = node.x + node.width / 2;
        const cy = node.y + node.height / 2;
        const fileName = node.filePath.split('/').pop() || node.filePath;
        if (node.reviewStatus === 'changes_requested') {
          points.push({
            nodeId: node.id,
            label: fileName,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.76,
            heat: 0.86,
            tier: 'hot',
            reason: 'Changes requested',
          });
        } else if (node.reviewStatus === 'pending') {
          points.push({
            nodeId: node.id,
            label: fileName,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.68,
            heat: Math.min(0.9, 0.66 + node.comments.length * 0.08),
            tier: node.comments.length > 0 ? 'bottleneck' : 'active',
            reason:
              node.comments.length > 0
                ? `${node.comments.length} open review comment${node.comments.length === 1 ? '' : 's'}`
                : 'Awaiting review',
          });
        } else {
          points.push({
            nodeId: node.id,
            label: fileName,
            cx,
            cy,
            radius: Math.max(node.width, node.height) * 0.5,
            heat: 0.28,
            tier: 'cool',
            reason: 'Approved output',
          });
        }
      }
    }

    return points.sort((a, b) => b.heat - a.heat);
  }, [board.nodes]);

  const dotStep = Math.max(14, 24 * board.viewport.zoom);
  const dpr = typeof window !== 'undefined' ? window.devicePixelRatio || 1 : 1;
  const snappedX = Math.round(board.viewport.x * dpr) / dpr;
  const snappedY = Math.round(board.viewport.y * dpr) / dpr;
  const worldTransform =
    Math.abs(board.viewport.zoom - 1) < 0.0005
      ? `translate(${snappedX}px, ${snappedY}px)`
      : `translate(${snappedX}px, ${snappedY}px) scale(${board.viewport.zoom})`;
  const cursorClass = isPanMode
    ? panStateRef.current
      ? 'cursor-grabbing'
      : 'cursor-grab'
    : OPERATOR_CREATE_TOOLS.has(activeTool)
      ? 'cursor-crosshair'
      : 'cursor-default';

  return (
    <div
      ref={containerRef}
      onPointerDown={handleCanvasPointerDown}
      onPointerMove={handleCanvasPointerMove}
      onPointerUp={handleCanvasPointerUp}
      style={{
        backgroundImage: 'radial-gradient(var(--canvas-dot) 1.25px, transparent 1.25px)',
        backgroundSize: `${dotStep}px ${dotStep}px`,
        backgroundPosition: `${snappedX}px ${snappedY}px`,
      }}
      className={`relative isolate flex-1 min-w-0 h-full overflow-hidden bg-[#F7F6F3] dark:bg-[#0F1218] select-none touch-none ${cursorClass}`}
    >
      {/* Floating Hub Context Strip (Active Squad + Mounted Client Directories) */}
      <div
        onPointerDown={(e) => e.stopPropagation()}
        className="absolute top-3.5 left-[74px] z-20 hidden md:flex items-center gap-3 px-3.5 py-2 rounded-xl bg-white/92 dark:bg-[#171B24]/92 backdrop-blur-sm border border-[#E5E2D9] dark:border-[#283040] shadow-[0_2px_10px_rgba(15,18,24,0.06)] text-xs"
      >
        <button
          type="button"
          onClick={() => onOpenStudioTab('teams')}
          className="flex items-center gap-2 text-[#14171F] dark:text-[#F1F4F9] hover:text-[#E05A47] transition-colors cursor-pointer"
        >
          <Users className="w-3.5 h-3.5 text-[#E05A47]" />
          <span className="font-medium whitespace-nowrap">
            {activeTeam?.name ?? 'No team selected'}
          </span>
          <span className="flex items-center -space-x-1 ml-0.5">
            {teamMembers.slice(0, 5).map((m) => (
              <MemberAvatar
                key={m.id}
                name={m.name}
                avatarUrl={m.avatarUrl}
                monogram={m.monogram}
                accentHex={m.accentHex}
                title={`${m.name} · ${m.role} (${m.cliRuntime}${m.model ? ` / ${m.model}` : ''} · ${m.effortLevel} effort)`}
                className="w-5 h-5 rounded-full ring-2 ring-white dark:ring-[#171B24]"
              />
            ))}
          </span>
        </button>

        <span className="text-[#D4D0C5] dark:text-[#2F384B]">|</span>

        <button
          type="button"
          onClick={() => onOpenStudioTab('devices')}
          className="flex items-center gap-1.5 text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap cursor-pointer"
        >
          <FolderGit2 className="w-3.5 h-3.5 text-[#2563EB] dark:text-[#60A5FA]" />
          <span className="tabular-nums">
            {mountedCount} mounted {mountedCount === 1 ? 'folder' : 'folders'}
          </span>
          <span aria-hidden="true">·</span>
          <span className="tabular-nums">
            {onlineDeviceCount}/{devices.length} devices online
          </span>
        </button>

        <span className="text-[#D4D0C5] dark:text-[#2F384B]">|</span>

        <button
          type="button"
          onClick={onToggleHeatmap}
          title="Toggle Spatial Flow Heatmap (highlights bottlenecks, active compute, and flow edges)"
          className={`flex items-center gap-1.5 font-medium transition-colors whitespace-nowrap cursor-pointer ${
            showHeatmap
              ? 'text-[#E05A47]'
              : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
          }`}
        >
          <Flame className="w-3.5 h-3.5" />
          <span>{showHeatmap ? 'Heatmap On' : 'Flow Heatmap'}</span>
        </button>
      </div>

      {/* Active Operator Placement Helper Banner */}
      {OPERATOR_CREATE_TOOLS.has(activeTool) && (
        <div className="fixed top-[68px] left-1/2 -translate-x-1/2 z-30 px-3.5 py-1.5 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium shadow-md flex items-center gap-2.5">
          <span>Click anywhere on the canvas to place a {activeTool}</span>
          <button
            type="button"
            onClick={() => onSetTool('select')}
            className="opacity-70 hover:opacity-100 cursor-pointer"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      )}

      {/* World Transform Layer */}
      <div
        style={{
          transform: worldTransform,
          transformOrigin: '0 0',
        }}
        className="absolute top-0 left-0"
      >
        {/* Spatial Flow Heatmap Overlay (World Coordinates, behind cards & above frames) */}
        {showHeatmap && (
          <svg
            className="overflow-visible pointer-events-none absolute top-0 left-0"
            width="1"
            height="1"
            style={{ zIndex: 4 }}
          >
            <defs>
              <radialGradient id="heat-bottleneck" cx="50%" cy="50%" r="50%">
                <stop offset="0%" stopColor="#EF4444" stopOpacity="0.48" />
                <stop offset="48%" stopColor="#F59E0B" stopOpacity="0.24" />
                <stop offset="100%" stopColor="#F59E0B" stopOpacity="0" />
              </radialGradient>
              <radialGradient id="heat-hot" cx="50%" cy="50%" r="50%">
                <stop offset="0%" stopColor="#E05A47" stopOpacity="0.44" />
                <stop offset="52%" stopColor="#F97316" stopOpacity="0.2" />
                <stop offset="100%" stopColor="#F97316" stopOpacity="0" />
              </radialGradient>
              <radialGradient id="heat-active" cx="50%" cy="50%" r="50%">
                <stop offset="0%" stopColor="#2563EB" stopOpacity="0.34" />
                <stop offset="55%" stopColor="#0EA5E9" stopOpacity="0.16" />
                <stop offset="100%" stopColor="#0EA5E9" stopOpacity="0" />
              </radialGradient>
              <radialGradient id="heat-cool" cx="50%" cy="50%" r="50%">
                <stop offset="0%" stopColor="#16A34A" stopOpacity="0.24" />
                <stop offset="58%" stopColor="#22C55E" stopOpacity="0.1" />
                <stop offset="100%" stopColor="#22C55E" stopOpacity="0" />
              </radialGradient>
            </defs>

            {heatmapPoints.map((pt) => (
              <g key={`heat-${pt.nodeId}`}>
                <circle
                  cx={pt.cx}
                  cy={pt.cy}
                  r={pt.radius}
                  fill={`url(#heat-${pt.tier})`}
                  className={pt.tier === 'bottleneck' || pt.tier === 'hot' ? 'animate-heat-pulse' : undefined}
                />
                <circle
                  cx={pt.cx}
                  cy={pt.cy}
                  r={pt.radius * 0.62}
                  fill="none"
                  stroke={
                    pt.tier === 'bottleneck'
                      ? '#EF4444'
                      : pt.tier === 'hot'
                        ? '#F97316'
                        : pt.tier === 'active'
                          ? '#2563EB'
                          : '#16A34A'
                  }
                  strokeOpacity={0.28}
                  strokeWidth={1.5}
                  strokeDasharray="6 6"
                />
              </g>
            ))}

            {/* Glowing Heat Flow Ribbons along active edges */}
            {board.edges.map((edge) => {
              const src = nodeMap.get(edge.sourceId);
              const dst = nodeMap.get(edge.targetId);
              if (!src || !dst) return null;
              const { path } = computeEdgeCurve(src, dst);
              const isHotEdge =
                (src.type === 'agent' &&
                  (src.status === 'error' ||
                    src.status === 'stuck' ||
                    (src.status === 'needs_you' || src.status === 'waiting_human') ||
                    src.status === 'revising' ||
                    src.status === 'running')) ||
                (dst.type === 'agent' &&
                  (dst.status === 'error' ||
                    dst.status === 'stuck' ||
                    (dst.status === 'needs_you' || dst.status === 'waiting_human') ||
                    dst.status === 'running'));
              if (!isHotEdge) return null;
              const isBottleneckEdge =
                (src.type === 'agent' &&
                  (src.status === 'error' || src.status === 'stuck' || (src.status === 'needs_you' || src.status === 'waiting_human'))) ||
                (dst.type === 'agent' &&
                  (dst.status === 'error' || dst.status === 'stuck' || (dst.status === 'needs_you' || dst.status === 'waiting_human')));
              return (
                <path
                  key={`heat-edge-${edge.id}`}
                  d={path}
                  fill="none"
                  stroke={isBottleneckEdge ? '#EF4444' : '#3B82F6'}
                  strokeWidth={14}
                  strokeLinecap="round"
                  strokeOpacity={0.14}
                />
              );
            })}
          </svg>
        )}

        {/* Read-Only Orchestrator-Managed SVG Dependency Wire Layer */}
        <svg
          className="overflow-visible pointer-events-none absolute top-0 left-0"
          width="1"
          height="1"
          style={{ zIndex: 6 }}
        >
          <defs>
            <marker
              id="teef-arrow"
              viewBox="0 0 10 10"
              refX="8"
              refY="5"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#94A0B8" />
            </marker>
            <marker
              id="teef-arrow-active"
              viewBox="0 0 10 10"
              refX="8"
              refY="5"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#2563EB" />
            </marker>
          </defs>

          {board.edges.map((edge: CanvasEdge) => {
            const src = nodeMap.get(edge.sourceId);
            const dst = nodeMap.get(edge.targetId);
            if (!src || !dst) return null;

            const { path, midX, midY } = computeEdgeCurve(src, dst);
            const isBlockedEdge =
              edge.kind === 'dependency' &&
              ((src.type === 'agent' &&
                (src.status === 'error' || src.status === 'stuck' || (src.status === 'needs_you' || src.status === 'waiting_human'))) ||
                (dst.type === 'agent' &&
                  (dst.status === 'queued' || dst.status === 'error' || dst.status === 'stuck')));
            const isFlowActive =
              (src.type === 'agent' && (src.status === 'running' || src.status === 'revising')) ||
              (dst.type === 'agent' &&
                (dst.status === 'running' || dst.status === 'revising') &&
                edge.kind === 'dependency');
            const isHovered = hoveredEdgeId === edge.id;
            const isContext = edge.kind === 'context';

            const strokeColor = isBlockedEdge
              ? '#D97706'
              : isFlowActive
                ? '#2563EB'
                : isContext
                  ? '#0D9488'
                  : '#9CA3AF';

            return (
              <g
                key={edge.id}
                className="pointer-events-auto"
                onMouseEnter={() => setHoveredEdgeId(edge.id)}
                onMouseLeave={() => setHoveredEdgeId(null)}
              >
                <path d={path} fill="none" stroke="transparent" strokeWidth={14} />
                <path
                  d={path}
                  fill="none"
                  stroke={strokeColor}
                  strokeWidth={isHovered ? 2.2 : isFlowActive ? 2.1 : 1.7}
                  strokeDasharray={isContext ? '5 5' : undefined}
                  strokeOpacity={isContext ? 0.65 : 0.85}
                  markerEnd={isFlowActive ? 'url(#teef-arrow-active)' : 'url(#teef-arrow)'}
                />

                {isFlowActive && (
                  <path
                    d={path}
                    fill="none"
                    stroke="#60A5FA"
                    strokeWidth={2.2}
                    strokeDasharray="6 18"
                    className="animate-wire-flow"
                  />
                )}

                {isHovered ? (
                  <g transform={`translate(${midX}, ${midY})`}>
                    <rect
                      x={-72}
                      y={-11}
                      width={144}
                      height={22}
                      rx={6}
                      className="fill-[#14171F] dark:fill-[#F1F4F9]"
                    />
                    <text
                      textAnchor="middle"
                      dominantBaseline="central"
                      className="fill-white dark:fill-[#0F1218] text-[10px] font-medium"
                    >
                      Orchestrator dependency
                    </text>
                  </g>
                ) : (
                  edge.label && (
                    <g transform={`translate(${midX}, ${midY})`}>
                      <rect
                        x={-26}
                        y={-10}
                        width={52}
                        height={20}
                        rx={5}
                        className="fill-white dark:fill-[#171B24] stroke-[#E5E2D9] dark:stroke-[#283040]"
                        strokeWidth={1}
                      />
                      <text
                        textAnchor="middle"
                        dominantBaseline="central"
                        className="fill-[#5B6270] dark:fill-[#94A0B8] text-[10px] font-medium"
                      >
                        {edge.label}
                      </text>
                    </g>
                  )
                )}
              </g>
            );
          })}
        </svg>

        {/* Spatial Nodes Layer (Zero Manual Connection Ports) */}
        {sortedNodes.map((node) => {
          const isSelected = selectedIds.includes(node.id);
          const isFocused = focusedNodeId === node.id;

          return (
            <div
              key={node.id}
              data-node-id={node.id}
              onPointerDown={(e) => handleNodePointerDown(e, node)}
              style={{
                position: 'absolute',
                left: node.x,
                top: node.y,
                width: node.width,
                ...(node.type === 'agent'
                  ? { minHeight: node.height }
                  : { height: node.height }),
                zIndex: node.type === 'frame' ? 1 : node.zIndex,
              }}
              className={`rounded-xl ${isFocused ? 'node-focus-ring' : ''}`}
            >
              {node.type === 'frame' && (
                <FrameNodeView
                  node={node}
                  childCount={frameChildCounts.get(node.id) ?? 0}
                  selected={isSelected}
                  onUpdate={(patch) => onUpdateNode(node.id, patch)}
                  onResizeStart={(e) => {
                    onBeginDrag();
                    resizeFrameRef.current = {
                      frameId: node.id,
                      startClientX: e.clientX,
                      startClientY: e.clientY,
                      origW: node.width,
                      origH: node.height,
                    };
                  }}
                />
              )}

              {node.type === 'goal' && (
                <GoalNodeView
                  node={node}
                  selected={isSelected}
                  onSteerGoal={onSteerGoalInChat}
                  onCloseGoal={() => onCloseGoal(node.id)}
                />
              )}

              {node.type === 'agent' && (() => {
                let waitingSummary = node.waitingOn;
                if (!waitingSummary && (node.status === 'needs_you' || node.status === 'waiting_human')) {
                  const openGate = board.inboxItems.find(
                    (i) => i.status === 'open' && i.nodeId === node.id
                  );
                  if (openGate) waitingSummary = `Waiting on Operator: ${openGate.title}`;
                }
                if (!waitingSummary && node.status === 'queued') {
                  const blockers: string[] = [];
                  for (const e of board.edges) {
                    if (e.targetId !== node.id || e.kind !== 'dependency') continue;
                    const src = nodeMap.get(e.sourceId);
                    if (!src) continue;
                    if (src.type === 'agent' && src.status !== 'done' && src.status !== 'approved') {
                      blockers.push(`${src.persona} (${src.status.replace('_', ' ')})`);
                    } else if (src.type === 'diff' && src.reviewStatus !== 'approved') {
                      const file = src.filePath.split('/').pop() || src.filePath;
                      blockers.push(`diff: ${file}`);
                    }
                  }
                  if (blockers.length > 0) {
                    waitingSummary = `Waiting on ${blockers.join(', ')}`;
                  }
                }
                return (
                  <AgentNodeView
                    node={node}
                    workspaceId={board.id}
                    skills={skills}
                    waitingSummary={waitingSummary}
                    selected={isSelected}
                    onOpenGate={() => onOpenGateForNode(node.id)}
                    onInspectPod={() => onInspectAgent(node.id)}
                  />
                );
              })()}

              {node.type === 'diff' && (
                <DiffNodeView
                  node={node}
                  selected={isSelected}
                  onApprove={() => onApproveDiff(node.id)}
                  onRequestChanges={(note) => onRequestDiffChanges(node.id, note)}
                  onAddComment={(text, line) => onAddDiffComment(node.id, text, line)}
                  onToggleResolveComment={(cid) => onResolveDiffComment(node.id, cid)}
                  onExpandModal={() => onInspectDiff(node.id)}
                />
              )}

              {node.type === 'memory' && (
                <MemoryNodeView
                  node={node}
                  selected={isSelected}
                  onAddEntry={(text, cat) => onAddMemoryEntry(node.id, text, cat)}
                  onRemoveEntry={(eid) => onRemoveMemoryEntry(node.id, eid)}
                />
              )}

              {node.type === 'sticky' && (
                <StickyNodeView
                  node={node}
                  selected={isSelected}
                  onUpdate={(patch) => onUpdateNode(node.id, patch)}
                />
              )}

              {node.type === 'image' && (
                <ImageNodeView
                  node={node}
                  deviceName={deviceNameById.get(node.deviceId)}
                  selected={isSelected}
                  onUpdate={(patch) => onUpdateNode(node.id, patch)}
                  onResizeStart={(e) => {
                    onBeginDrag();
                    resizeFrameRef.current = {
                      frameId: node.id,
                      startClientX: e.clientX,
                      startClientY: e.clientY,
                      origW: node.width,
                      origH: node.height,
                    };
                  }}
                />
              )}

              {node.type === 'attachment' && (
                <AttachmentNodeView
                  node={node}
                  selected={isSelected}
                />
              )}
            </div>
          );
        })}

        {marquee && (
          <div
            style={{
              position: 'absolute',
              left: Math.min(marquee.startX, marquee.curX),
              top: Math.min(marquee.startY, marquee.curY),
              width: Math.abs(marquee.curX - marquee.startX),
              height: Math.abs(marquee.curY - marquee.startY),
              zIndex: 999,
            }}
            className="border border-[#E05A47] bg-[#E05A47]/10 rounded pointer-events-none"
          />
        )}
      </div>

      {/* Floating Miro Contextual Toolbar */}
      {selectionToolbarPos && selectedIds.length > 0 && !marquee && (
        <div
          onPointerDown={(e) => e.stopPropagation()}
          style={{ left: selectionToolbarPos.x, top: selectionToolbarPos.y }}
          className="absolute -translate-x-1/2 z-40 flex items-center gap-1 px-2 py-1.5 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] shadow-[0_6px_22px_rgba(15,18,24,0.12)] dark:shadow-[0_6px_24px_rgba(0,0,0,0.45)]"
        >
          {allSelectedAreStickies && (
            <>
              {(Object.keys(STICKY_SWATCHES) as StickyColor[]).map((color) => (
                <button
                  key={color}
                  type="button"
                  title={`Color: ${color}`}
                  onClick={() => onSetStickyColor(selectedIds, color)}
                  className="w-5 h-5 rounded-full border border-black/15 transition-transform hover:scale-110 cursor-pointer"
                  style={{ backgroundColor: STICKY_SWATCHES[color].dot }}
                />
              ))}
              <div className="w-px h-4 bg-[#E5E2D9] dark:bg-[#283040] mx-1" />
            </>
          )}

          {singleSelectedFrame && (
            <>
              {(
                [
                  { tone: 'neutral', dot: '#94A3B8' },
                  { tone: 'blue', dot: '#3B82F6' },
                  { tone: 'amber', dot: '#F59E0B' },
                  { tone: 'emerald', dot: '#22C55E' },
                ] as { tone: FrameTone; dot: string }[]
              ).map(({ tone, dot }) => (
                <button
                  key={tone}
                  type="button"
                  title={`Zone tone: ${tone}`}
                  onClick={() => onUpdateNode(singleSelectedFrame.id, { tone })}
                  className="w-4 h-4 rounded-full border border-black/15 transition-transform hover:scale-110 cursor-pointer"
                  style={{ backgroundColor: dot }}
                />
              ))}
              <div className="w-px h-4 bg-[#E5E2D9] dark:bg-[#283040] mx-1" />
            </>
          )}

          {allSelectedAreOperatorEditable && (
            <button
              type="button"
              onClick={() => {
                const dupes = onDuplicateNodes(selectedIds);
                if (dupes.length > 0) onSelectIds(dupes);
              }}
              title="Duplicate"
              className="p-1.5 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
            >
              <Copy className="w-3.5 h-3.5" />
            </button>
          )}

          <button
            type="button"
            onClick={() => onBringToFront(selectedIds)}
            title="Bring to front"
            className="p-1.5 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
          >
            <Layers className="w-3.5 h-3.5" />
          </button>

          {allSelectedAreOperatorEditable && (
            <button
              type="button"
              onClick={() => {
                onDeleteNodes(selectedIds);
                onSelectIds([]);
              }}
              title="Delete selected"
              className="p-1.5 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#FEE2E2] dark:hover:bg-[#3B1818] hover:text-[#DC2626] dark:hover:text-[#F87171] transition-colors cursor-pointer"
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>
          )}
        </div>
      )}
    </div>
  );
};
