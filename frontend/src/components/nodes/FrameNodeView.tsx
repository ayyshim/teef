import React, { useEffect, useRef, useState } from 'react';
import { FrameNode } from '../../types/board';

interface FrameNodeViewProps {
  node: FrameNode;
  childCount: number;
  selected: boolean;
  onUpdate: (patch: Partial<FrameNode>) => void;
  onResizeStart: (e: React.PointerEvent) => void;
}

const TONE_STYLES: Record<
  FrameNode['tone'],
  { surface: string; border: string; label: string }
> = {
  neutral: {
    surface: 'bg-[#EFEDE7]/55 dark:bg-[#141821]/65',
    border: 'border-[#DDD9CE] dark:border-[#252C3B]',
    label: 'text-[#5B6270] dark:text-[#94A0B8]',
  },
  blue: {
    surface: 'bg-[#EEF4FC]/55 dark:bg-[#131C2B]/65',
    border: 'border-[#D2E1F4] dark:border-[#223452]',
    label: 'text-[#2563EB] dark:text-[#60A5FA]',
  },
  amber: {
    surface: 'bg-[#FDF6EB]/60 dark:bg-[#211A12]/65',
    border: 'border-[#F0DEC0] dark:border-[#3D301D]',
    label: 'text-[#B45309] dark:text-[#FBBF24]',
  },
  emerald: {
    surface: 'bg-[#EEF8F2]/55 dark:bg-[#111F19]/65',
    border: 'border-[#CDE7D7] dark:border-[#1E3B2E]',
    label: 'text-[#15803D] dark:text-[#4ADE80]',
  },
};

export const FrameNodeView: React.FC<FrameNodeViewProps> = ({
  node,
  childCount,
  selected,
  onUpdate,
  onResizeStart,
}) => {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(node.title);
  const inputRef = useRef<HTMLInputElement>(null);
  const editingRef = useRef(false);
  const style = TONE_STYLES[node.tone];

  useEffect(() => {
    if (!editing) {
      setDraft(node.title);
    }
  }, [editing, node.title]);

  useEffect(() => {
    if (!editing) return;
    const el = inputRef.current;
    if (!el) return;
    el.focus();
    el.select();
  }, [editing]);

  const startEditing = (e: React.MouseEvent) => {
    e.stopPropagation();
    setDraft(node.title);
    editingRef.current = true;
    setEditing(true);
  };

  const commitEditing = (revert = false) => {
    if (!editingRef.current) return;
    editingRef.current = false;
    setEditing(false);
    if (revert) {
      setDraft(node.title);
      return;
    }
    const nextTitle = draft.trim() || node.title;
    setDraft(nextTitle);
    if (nextTitle !== node.title) {
      onUpdate({ title: nextTitle });
    }
  };

  return (
    <div
      className={`relative h-full w-full rounded-2xl border transition-colors duration-150 ${style.surface} ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
          : style.border
      }`}
    >
      {/* Frame Header */}
      <div
        className={`flex items-center justify-between px-5 pt-4 pb-2 ${editing ? '' : 'select-none'}`}
      >
        <div className="flex items-baseline gap-2.5 min-w-0">
          <span
            className={`font-mono-tabular text-xs font-semibold ${style.label}`}
          >
            {node.phaseLabel}.
          </span>
          {editing ? (
            <input
              ref={inputRef}
              value={draft}
              onPointerDown={(e) => e.stopPropagation()}
              onMouseDown={(e) => e.stopPropagation()}
              onClick={(e) => e.stopPropagation()}
              onDoubleClick={(e) => e.stopPropagation()}
              onChange={(e) => setDraft(e.target.value)}
              onBlur={() => commitEditing(false)}
              onKeyDown={(e) => {
                e.stopPropagation();
                if (e.key === 'Enter') {
                  e.preventDefault();
                  commitEditing(false);
                } else if (e.key === 'Escape') {
                  e.preventDefault();
                  commitEditing(true);
                }
              }}
              className="font-display text-sm font-semibold bg-white dark:bg-[#171B24] text-[#14171F] dark:text-[#F1F4F9] px-1.5 py-0.5 rounded border border-[#E05A47] outline-none select-text min-w-[140px]"
            />
          ) : (
            <h3
              onDoubleClick={startEditing}
              title="Double-click to rename frame"
              className="font-display text-sm font-semibold tracking-tight text-[#14171F] dark:text-[#F1F4F9] truncate cursor-text min-w-[40px]"
            >
              {node.title}
            </h3>
          )}
        </div>

        <span className="text-xs text-[#6E7583] dark:text-[#8692AA] tabular-nums whitespace-nowrap shrink-0">
          {childCount} {childCount === 1 ? 'card' : 'cards'}
        </span>
      </div>

      {/* Subtle Bottom-Right Resize Handle */}
      <div
        onPointerDown={(e) => {
          e.stopPropagation();
          onResizeStart(e);
        }}
        title="Drag to resize frame"
        className="absolute bottom-1.5 right-1.5 w-5 h-5 cursor-nwse-resize flex items-end justify-end p-1 opacity-40 hover:opacity-100 transition-opacity"
      >
        <svg width="10" height="10" viewBox="0 0 10 10" className="text-[#5B6270] dark:text-[#94A0B8]">
          <path d="M9 1L1 9M9 5L5 9" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
        </svg>
      </div>
    </div>
  );
};
