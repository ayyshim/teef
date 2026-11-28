import React, { useMemo, useState } from 'react';
import {
  Crosshair,
  Flame,
  Grid3X3,
  HelpCircle,
  Maximize,
  Minus,
  Plus,
  X,
} from 'lucide-react';
import { CanvasNode, ViewportState } from '../types/board';

interface MinimapControlsProps {
  nodes: CanvasNode[];
  viewport: ViewportState;
  canvasWidth: number;
  canvasHeight: number;
  snapToGrid: boolean;
  showHeatmap: boolean;
  drawerOpen: boolean;
  onToggleSnap: () => void;
  onToggleHeatmap: () => void;
  onFocusNode: (nodeId: string) => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onResetZoom: () => void;
  onFitView: () => void;
  onPanToWorldPoint: (worldX: number, worldY: number) => void;
}

export const MinimapControls: React.FC<MinimapControlsProps> = ({
  nodes,
  viewport,
  canvasWidth,
  canvasHeight,
  snapToGrid,
  showHeatmap,
  drawerOpen,
  onToggleSnap,
  onToggleHeatmap,
  onFocusNode,
  onZoomIn,
  onZoomOut,
  onResetZoom,
  onFitView,
  onPanToWorldPoint,
}) => {
  const [showShortcuts, setShowShortcuts] = useState(false);

  const mapWidth = 224;
  const mapHeight = 110;

  const bounds = useMemo(() => {
    if (nodes.length === 0) {
      return { minX: 0, minY: 0, width: 1600, height: 1000 };
    }
    const minX = Math.min(...nodes.map((n) => n.x)) - 120;
    const minY = Math.min(...nodes.map((n) => n.y)) - 120;
    const maxX = Math.max(...nodes.map((n) => n.x + n.width)) + 120;
    const maxY = Math.max(...nodes.map((n) => n.y + n.height)) + 120;
    return {
      minX,
      minY,
      width: Math.max(800, maxX - minX),
      height: Math.max(500, maxY - minY),
    };
  }, [nodes]);

  const heatmapSummary = useMemo(() => {
    const items: {
      nodeId: string;
      label: string;
      tier: 'bottleneck' | 'hot' | 'active' | 'cool';
      heat: number;
      reason: string;
    }[] = [];

    for (const node of nodes) {
      if (node.type === 'agent') {
        if ((node.status === 'needs_you' || node.status === 'waiting_human')) {
          items.push({
            nodeId: node.id,
            label: node.persona,
            tier: 'bottleneck',
            heat: 0.96,
            reason: 'Waiting on approval gate',
          });
        } else if (node.status === 'revising') {
          items.push({
            nodeId: node.id,
            label: node.persona,
            tier: 'hot',
            heat: 0.84,
            reason: 'Mid-flight revision',
          });
        } else if (node.status === 'running') {
          items.push({
            nodeId: node.id,
            label: node.persona,
            tier: 'active',
            heat: 0.68,
            reason: `${node.cliRuntime || 'Agent'} running`,
          });
        } else if (node.status === 'done') {
          items.push({
            nodeId: node.id,
            label: node.persona,
            tier: 'cool',
            heat: 0.3,
            reason: 'Verified & complete',
          });
        }
      } else if (node.type === 'diff') {
        const fname = node.filePath.split('/').pop() || node.filePath;
        if (node.reviewStatus === 'changes_requested') {
          items.push({
            nodeId: node.id,
            label: fname,
            tier: 'hot',
            heat: 0.86,
            reason: 'Changes requested',
          });
        } else if (node.reviewStatus === 'pending') {
          items.push({
            nodeId: node.id,
            label: fname,
            tier: node.comments.length > 0 ? 'bottleneck' : 'active',
            heat: node.comments.length > 0 ? 0.9 : 0.64,
            reason:
              node.comments.length > 0
                ? `${node.comments.length} open comment${node.comments.length === 1 ? '' : 's'}`
                : 'Awaiting review',
          });
        }
      }
    }

    items.sort((a, b) => b.heat - a.heat);
    const bottlenecks = items.filter((i) => i.tier === 'bottleneck').length;
    return {
      topItems: items.slice(0, 2),
      bottlenecks,
    };
  }, [nodes]);

  const scale = Math.min(mapWidth / bounds.width, mapHeight / bounds.height);

  // Viewport rectangle in world coordinates
  const vpWorldX = -viewport.x / viewport.zoom;
  const vpWorldY = -viewport.y / viewport.zoom;
  const vpWorldW = canvasWidth / viewport.zoom;
  const vpWorldH = canvasHeight / viewport.zoom;

  const handleMapPointer = (e: React.PointerEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const mx = e.clientX - rect.left;
    const my = e.clientY - rect.top;
    const worldX = bounds.minX + mx / scale;
    const worldY = bounds.minY + my / scale;
    onPanToWorldPoint(worldX, worldY);
  };

  return (
    <div
      className={`fixed bottom-4 z-30 flex flex-col items-end gap-2 select-none transition-[right] duration-200 ${
        drawerOpen ? 'right-[418px]' : 'right-4'
      }`}
    >
      {/* Shortcuts Popover */}
      {showShortcuts && (
        <div className="w-[238px] p-3.5 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] shadow-lg text-xs space-y-2">
          <div className="font-display font-semibold text-[#14171F] dark:text-[#F1F4F9]">
            Workspace Shortcuts
          </div>
          <div className="grid grid-cols-[1fr_auto] gap-y-1.5 gap-x-4 text-[#5B6270] dark:text-[#94A0B8]">
            <span>Select / Hand Pan</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">V / H</span>
            <span>Sticky / Frame / Memory</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">N / F / M</span>
            <span>Ask Orchestrator</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">O</span>
            <span>Pan canvas</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">Scroll / Space+Drag</span>
            <span>Zoom canvas</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">Pinch / Cmd+Scroll</span>
            <span>Fit entire board</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">0</span>
            <span>Undo / Redo</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">Cmd+Z</span>
            <span>Delete note / frame</span>
            <span className="font-mono-tabular text-[#14171F] dark:text-[#F1F4F9]">Del / Backspace</span>
          </div>
        </div>
      )}

      {/* Spatial Flow Heatmap Legend & Live Hotspots — stacked cleanly on top of Minimap */}
      {showHeatmap && (
        <div className="hidden sm:block w-[238px] rounded-xl bg-white/95 dark:bg-[#171B24]/95 backdrop-blur-sm border border-[#E5E2D9] dark:border-[#283040] shadow-[0_4px_16px_rgba(15,18,24,0.08)] dark:shadow-[0_6px_22px_rgba(0,0,0,0.4)] p-3 space-y-2 text-xs">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 font-display font-semibold text-[12px] text-[#14171F] dark:text-[#F1F4F9]">
              <Flame className="w-3.5 h-3.5 text-[#E05A47]" />
              <span>Spatial Flow</span>
            </div>
            <button
              type="button"
              onClick={onToggleHeatmap}
              title="Hide spatial flow heatmap"
              aria-label="Hide spatial flow heatmap"
              className="text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>

          <div className="grid grid-cols-2 gap-x-2 gap-y-1 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8]">
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-[#EF4444]" />
              Bottleneck
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-[#F97316]" />
              Revising
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-[#2563EB]" />
              Active Flow
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span className="w-2 h-2 rounded-full bg-[#16A34A]" />
              Verified
            </span>
          </div>

          {heatmapSummary.topItems.length > 0 && (
            <div className="pt-2 border-t border-[#ECEAE3] dark:border-[#232A38] space-y-1.5">
              {heatmapSummary.topItems.map((pt) => {
                const dotColor =
                  pt.tier === 'bottleneck'
                    ? '#EF4444'
                    : pt.tier === 'hot'
                      ? '#F97316'
                      : pt.tier === 'active'
                        ? '#2563EB'
                        : '#16A34A';
                return (
                  <button
                    key={pt.nodeId}
                    type="button"
                    onClick={() => onFocusNode(pt.nodeId)}
                    className="w-full text-left flex items-center justify-between gap-2 group cursor-pointer"
                  >
                    <div className="min-w-0 flex items-center gap-1.5">
                      <span
                        className="w-1.5 h-1.5 rounded-full shrink-0"
                        style={{ backgroundColor: dotColor }}
                      />
                      <span className="text-[11px] font-medium text-[#14171F] dark:text-[#F1F4F9] truncate group-hover:text-[#E05A47] transition-colors">
                        {pt.label}
                      </span>
                      <span className="text-[10.5px] text-[#8D93A0] truncate">
                        · {pt.reason}
                      </span>
                    </div>
                    <Crosshair className="w-3 h-3 text-[#8D93A0] group-hover:text-[#E05A47] shrink-0" />
                  </button>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* Interactive Miniature Map */}
      <div className="hidden sm:block rounded-xl bg-white/95 dark:bg-[#171B24]/95 backdrop-blur-sm border border-[#E5E2D9] dark:border-[#283040] shadow-[0_4px_16px_rgba(15,18,24,0.08)] dark:shadow-[0_6px_22px_rgba(0,0,0,0.4)] p-1.5">
        <svg
          width={mapWidth}
          height={mapHeight}
          onPointerDown={(e) => {
            handleMapPointer(e);
            e.currentTarget.setPointerCapture(e.pointerId);
          }}
          onPointerMove={(e) => {
            if (e.buttons === 1) handleMapPointer(e);
          }}
          className="rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] cursor-crosshair block"
        >
          <defs>
            <linearGradient id="minimap-pod-shimmer" x1="0%" y1="0%" x2="100%" y2="0%">
              <stop offset="0%" stopColor="#FFFFFF" stopOpacity="0" />
              <stop offset="50%" stopColor="#FFFFFF" stopOpacity="0.8" />
              <stop offset="100%" stopColor="#FFFFFF" stopOpacity="0" />
            </linearGradient>
            {nodes.map((node, idx) => {
              const isWorking =
                node.type === 'agent' &&
                (node.status === 'running' || node.status === 'revising');
              if (!isWorking) return null;
              const x = (node.x - bounds.minX) * scale;
              const y = (node.y - bounds.minY) * scale;
              const w = Math.max(4, node.width * scale);
              const h = Math.max(4, node.height * scale);
              return (
                <clipPath key={`clip-${node.id}`} id={`minimap-pod-clip-${idx}`}>
                  <rect x={x} y={y} width={w} height={h} rx={2} />
                </clipPath>
              );
            })}
          </defs>

          {nodes.map((node, idx) => {
            const x = (node.x - bounds.minX) * scale;
            const y = (node.y - bounds.minY) * scale;
            const w = Math.max(4, node.width * scale);
            const h = Math.max(4, node.height * scale);
            const isWorking =
              node.type === 'agent' &&
              (node.status === 'running' || node.status === 'revising');
            const fill =
              node.type === 'frame'
                ? 'rgba(148,163,184,0.18)'
                : node.type === 'goal'
                  ? '#E05A47'
                  : node.type === 'agent' && node.status === 'error'
                    ? '#DC2626'
                    : node.type === 'agent' && node.status === 'stuck'
                      ? '#EA580C'
                      : node.type === 'agent' && (node.status === 'needs_you' || node.status === 'waiting_human')
                        ? '#EF4444'
                        : node.type === 'agent' && node.status === 'revising'
                          ? '#F97316'
                          : node.type === 'agent' && node.status === 'running'
                            ? '#2563EB'
                            : node.type === 'agent' && (node.status === 'done' || node.status === 'approved')
                              ? '#16A34A'
                              : node.type === 'diff'
                                ? '#2563EB'
                                : node.type === 'sticky'
                                  ? '#EAB308'
                                  : node.type === 'attachment' || node.type === 'image'
                                    ? '#7C3AED'
                                    : '#64748B';
            if (isWorking) {
              return (
                <g key={node.id}>
                  <rect
                    x={x - 1.5}
                    y={y - 1.5}
                    width={w + 3}
                    height={h + 3}
                    rx={3}
                    fill="none"
                    stroke={fill}
                    strokeWidth={1.3}
                    className="animate-minimap-glow"
                  />
                  <rect
                    x={x}
                    y={y}
                    width={w}
                    height={h}
                    rx={2}
                    fill={fill}
                    fillOpacity={0.92}
                    className="animate-minimap-shimmer"
                  />
                  <g clipPath={`url(#minimap-pod-clip-${idx})`}>
                    <rect
                      x={x}
                      y={y}
                      width={Math.max(6, w * 0.9)}
                      height={h}
                      fill="url(#minimap-pod-shimmer)"
                      className="animate-minimap-sweep"
                    />
                  </g>
                </g>
              );
            }
            return (
              <rect
                key={node.id}
                x={x}
                y={y}
                width={w}
                height={h}
                rx={node.type === 'frame' ? 3 : 2}
                fill={fill}
                fillOpacity={node.type === 'frame' ? 0.5 : 0.82}
              />
            );
          })}

          {/* Viewport Indicator */}
          <rect
            x={(vpWorldX - bounds.minX) * scale}
            y={(vpWorldY - bounds.minY) * scale}
            width={Math.max(12, vpWorldW * scale)}
            height={Math.max(10, vpWorldH * scale)}
            rx={2}
            fill="rgba(224,90,71,0.08)"
            stroke="#E05A47"
            strokeWidth={1.2}
          />
        </svg>
      </div>

      {/* Zoom, Heatmap & Snap Toolbar */}
      <div className="flex items-center gap-1 p-1 rounded-xl bg-white/95 dark:bg-[#171B24]/95 backdrop-blur-sm border border-[#E5E2D9] dark:border-[#283040] shadow-[0_4px_16px_rgba(15,18,24,0.08)] dark:shadow-[0_6px_22px_rgba(0,0,0,0.4)]">
        <button
          type="button"
          onClick={onToggleHeatmap}
          title={showHeatmap ? 'Spatial flow heatmap: On' : 'Spatial flow heatmap: Off'}
          aria-label="Toggle spatial flow heatmap"
          className={`w-8 h-8 rounded-lg inline-flex items-center justify-center transition-colors cursor-pointer ${
            showHeatmap
              ? 'bg-[#F2F0EB] dark:bg-[#232A38] text-[#E05A47]'
              : 'text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38]'
          }`}
        >
          <Flame className="w-4 h-4" />
        </button>

        <button
          type="button"
          onClick={onToggleSnap}
          title={snapToGrid ? 'Snap to grid: On' : 'Snap to grid: Off'}
          className={`w-8 h-8 rounded-lg inline-flex items-center justify-center transition-colors cursor-pointer ${
            snapToGrid
              ? 'bg-[#F2F0EB] dark:bg-[#232A38] text-[#E05A47]'
              : 'text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38]'
          }`}
        >
          <Grid3X3 className="w-4 h-4" />
        </button>

        <div className="w-px h-4 bg-[#E5E2D9] dark:bg-[#283040] mx-0.5" />

        <button
          type="button"
          onClick={onZoomOut}
          title="Zoom out"
          aria-label="Zoom out"
          className="w-8 h-8 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
        >
          <Minus className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={onResetZoom}
          title="Reset zoom to 100%"
          className="px-2 h-8 rounded-lg font-mono-tabular text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] transition-colors cursor-pointer"
        >
          {Math.round(viewport.zoom * 100)}%
        </button>

        <button
          type="button"
          onClick={onZoomIn}
          title="Zoom in"
          aria-label="Zoom in"
          className="w-8 h-8 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
        >
          <Plus className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={onFitView}
          title="Fit board to view (0)"
          aria-label="Fit board to view"
          className="w-8 h-8 rounded-lg inline-flex items-center justify-center text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
        >
          <Maximize className="w-3.5 h-3.5" />
        </button>

        <button
          type="button"
          onClick={() => setShowShortcuts((v) => !v)}
          title="Keyboard shortcuts"
          aria-label="Keyboard shortcuts"
          className={`w-8 h-8 rounded-lg inline-flex items-center justify-center transition-colors cursor-pointer ${
            showShortcuts
              ? 'bg-[#F2F0EB] dark:bg-[#232A38] text-[#E05A47]'
              : 'text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38]'
          }`}
        >
          <HelpCircle className="w-4 h-4" />
        </button>
      </div>
    </div>
  );
};
