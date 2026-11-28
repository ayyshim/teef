import React, { useEffect, useRef, useState } from 'react';
import { StickyColor, StickyNode } from '../../types/board';
import { formatMentionTag, getShortId } from '../../lib/shortId';
import { ShortIdBadge } from '../ShortIdBadge';

interface StickyNodeViewProps {
  node: StickyNode;
  selected: boolean;
  onUpdate: (patch: Partial<StickyNode>) => void;
}

export const STICKY_SWATCHES: Record<
  StickyColor,
  { bg: string; border: string; text: string; muted: string; dot: string }
> = {
  butter: {
    bg: 'bg-[#FFF4C2] dark:bg-[#3A3114]',
    border: 'border-[#EEDB8B] dark:border-[#5C4D1E]',
    text: 'text-[#3A2E07] dark:text-[#FDF3C4]',
    muted: 'text-[#7A6520] dark:text-[#D9C477]',
    dot: '#F5D042',
  },
  mint: {
    bg: 'bg-[#D8F5E5] dark:bg-[#143326]',
    border: 'border-[#B2E3C9] dark:border-[#23543F]',
    text: 'text-[#113825] dark:text-[#D1FAE5]',
    muted: 'text-[#386B51] dark:text-[#86C9A6]',
    dot: '#4ADE80',
  },
  sky: {
    bg: 'bg-[#DCEEFF] dark:bg-[#152B42]',
    border: 'border-[#B7D8FA] dark:border-[#24476B]',
    text: 'text-[#112E4D] dark:text-[#DBEAFE]',
    muted: 'text-[#3B648F] dark:text-[#8CB8E8]',
    dot: '#60A5FA',
  },
  blush: {
    bg: 'bg-[#FDE2DD] dark:bg-[#3D1D1A]',
    border: 'border-[#F5C0B6] dark:border-[#632F2A]',
    text: 'text-[#4A1A15] dark:text-[#FEE2E2]',
    muted: 'text-[#8C463E] dark:text-[#E5A39B]',
    dot: '#F87171',
  },
  sand: {
    bg: 'bg-[#F1ECE2] dark:bg-[#2A2620]',
    border: 'border-[#DDD4C4] dark:border-[#463F34]',
    text: 'text-[#2E2921] dark:text-[#F3EFE6]',
    muted: 'text-[#73695A] dark:text-[#B5AA98]',
    dot: '#D6C7B2',
  },
};

export const StickyNodeView: React.FC<StickyNodeViewProps> = ({
  node,
  selected,
  onUpdate,
}) => {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(node.text);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const editingRef = useRef(false);
  const swatch = STICKY_SWATCHES[node.color];

  useEffect(() => {
    if (!editing) {
      setDraft(node.text);
    }
  }, [editing, node.text]);

  useEffect(() => {
    if (!editing) return;
    const el = textareaRef.current;
    if (!el) return;
    el.focus();
    const len = el.value.length;
    el.setSelectionRange(len, len);
  }, [editing]);

  const startEditing = (e: React.MouseEvent) => {
    e.stopPropagation();
    setDraft(node.text);
    editingRef.current = true;
    setEditing(true);
  };

  const commitEditing = () => {
    if (!editingRef.current) return;
    editingRef.current = false;
    setEditing(false);
    if (draft !== node.text) {
      onUpdate({ text: draft });
    }
  };

  return (
    <div
      onDoubleClick={startEditing}
      onPointerDown={editing ? (e) => e.stopPropagation() : undefined}
      className={`h-full w-full rounded-lg border p-3.5 flex flex-col justify-between shadow-[0_3px_12px_rgba(15,18,24,0.08)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.35)] transition-colors duration-150 ${swatch.bg} ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/25'
          : swatch.border
      }`}
    >
      {editing ? (
        <textarea
          ref={textareaRef}
          value={draft}
          onPointerDown={(e) => e.stopPropagation()}
          onMouseDown={(e) => e.stopPropagation()}
          onClick={(e) => e.stopPropagation()}
          onDoubleClick={(e) => e.stopPropagation()}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={commitEditing}
          onKeyDown={(e) => {
            e.stopPropagation();
            if (e.key === 'Escape' || (e.key === 'Enter' && (e.metaKey || e.ctrlKey))) {
              e.preventDefault();
              commitEditing();
            }
          }}
          className={`w-full flex-1 resize-none bg-transparent text-xs leading-relaxed outline-none select-text ${swatch.text}`}
        />
      ) : (
        <p
          title="Double-click to edit sticky note"
          className={`text-xs leading-relaxed whitespace-pre-wrap overflow-hidden flex-1 cursor-text ${swatch.text}`}
        >
          {node.text}
        </p>
      )}

      <div className={`pt-2 flex items-center justify-between gap-2 text-[11px] ${swatch.muted}`}>
        <span className="truncate">{node.author}</span>
        <ShortIdBadge
          tag={formatMentionTag('n', getShortId(node, 'sticky'))}
          variant="sticky"
        />
      </div>
    </div>
  );
};
