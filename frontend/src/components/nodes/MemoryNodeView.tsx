import React, { useState } from 'react';
import { BookOpen, Plus, X } from 'lucide-react';
import { MemoryEntry, MemoryNode } from '../../types/board';
import { formatMentionTag, getMemoryEntryMentionTag, getShortId } from '../../lib/shortId';
import { ShortIdBadge } from '../ShortIdBadge';

interface MemoryNodeViewProps {
  node: MemoryNode;
  selected: boolean;
  onAddEntry: (text: string, category: MemoryEntry['category']) => void;
  onRemoveEntry: (entryId: string) => void;
}

export const MemoryNodeView: React.FC<MemoryNodeViewProps> = ({
  node,
  selected,
  onAddEntry,
  onRemoveEntry,
}) => {
  const [adding, setAdding] = useState(false);
  const [text, setText] = useState('');
  const [category, setCategory] = useState<MemoryEntry['category']>('Decision');

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!text.trim()) return;
    onAddEntry(text, category);
    setText('');
    setAdding(false);
  };

  return (
    <div
      className={`h-full w-full rounded-xl bg-white dark:bg-[#171B24] border flex flex-col justify-between p-4 shadow-[0_2px_10px_rgba(15,18,24,0.05)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.3)] transition-colors duration-150 ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
          : 'border-[#E5E2D9] dark:border-[#283040]'
      }`}
    >
      {/* Header */}
      <div className="flex items-center justify-between gap-2 pb-2 border-b border-[#ECEAE3] dark:border-[#232A38]">
        <div className="flex items-center gap-2 min-w-0">
          <BookOpen className="w-3.5 h-3.5 text-[#0D9488] dark:text-[#2DD4BF] shrink-0" />
          <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
            {node.title}
          </h4>
        </div>
        <div className="flex items-center gap-1.5 shrink-0">
          <ShortIdBadge tag={formatMentionTag('n', getShortId(node, 'memory'))} />
          <span className="text-[11px] font-mono-tabular text-[#5B6270] dark:text-[#94A0B8] whitespace-nowrap">
            {node.entries.length} pinned
          </span>
        </div>
      </div>

      {/* Memory Entries */}
      <div
        onPointerDown={(e) => e.stopPropagation()}
        className="flex-1 min-h-0 overflow-y-auto divide-y divide-[#F0EEE8] dark:divide-[#232A38] my-1.5 pr-0.5"
      >
        {node.entries.length === 0 ? (
          <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] py-4">
            No shared decisions yet. Pin constraints so every agent stays aligned.
          </p>
        ) : (
          node.entries.map((entry) => (
            <div key={entry.id} className="py-2 group flex items-start justify-between gap-2">
              <div className="space-y-0.5 min-w-0">
                <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                  <span className="font-medium text-[#0F766E] dark:text-[#5EEAD4]">
                    {entry.category}
                  </span>
                  <ShortIdBadge tag={getMemoryEntryMentionTag(entry)} />
                  <span aria-hidden="true">·</span>
                  <span>{entry.source}</span>
                  <span aria-hidden="true">·</span>
                  <span>{entry.updatedAt}</span>
                </div>
                <p className="text-xs leading-relaxed text-[#1E2430] dark:text-[#DCE3F0]">
                  {entry.text}
                </p>
              </div>
              <button
                type="button"
                onClick={() => onRemoveEntry(entry.id)}
                title="Remove memory entry"
                className="opacity-0 group-hover:opacity-100 p-1 rounded text-[#8D93A0] hover:text-[#DC2626] transition-opacity shrink-0 cursor-pointer"
              >
                <X className="w-3 h-3" />
              </button>
            </div>
          ))
        )}
      </div>

      {/* Inline Composer */}
      <div
        onPointerDown={(e) => e.stopPropagation()}
        className="pt-2 border-t border-[#ECEAE3] dark:border-[#232A38]"
      >
        {adding ? (
          <form onSubmit={submit} className="space-y-1.5">
            <div className="flex items-center gap-1.5">
              {(['Decision', 'Constraint', 'Convention'] as const).map((cat) => (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setCategory(cat)}
                  className={`px-2 py-0.5 rounded text-[11px] font-medium transition-colors cursor-pointer ${
                    category === cat
                      ? 'bg-[#14171F] text-white dark:bg-[#F1F4F9] dark:text-[#0F1218]'
                      : 'text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38]'
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-1.5">
              <input
                autoFocus
                value={text}
                onChange={(e) => setText(e.target.value)}
                placeholder="Add shared rule or decision..."
                className="flex-1 text-xs px-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
              />
              <button
                type="submit"
                className="px-2.5 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
              >
                Pin
              </button>
            </div>
          </form>
        ) : (
          <button
            type="button"
            onClick={() => setAdding(true)}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
          >
            <Plus className="w-3.5 h-3.5" />
            Pin team constraint or decision
          </button>
        )}
      </div>
    </div>
  );
};
