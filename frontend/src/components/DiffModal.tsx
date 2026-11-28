import React, { useState } from 'react';
import { Check, CheckCircle2, FileCode2, RotateCcw, Send, X } from 'lucide-react';
import { CanvasNode, DiffNode } from '../types/board';
import { outputKind, prefersDiff } from '../lib/output/registry';
import { formatMentionTag, getShortId } from '../lib/shortId';
import { OutputPreview } from './output';
import { ShortIdBadge } from './ShortIdBadge';

interface DiffModalProps {
  diff: DiffNode | null;
  /** Board nodes; an HTML prototype preview pulls its sibling CSS/JS outputs from them. */
  nodes?: CanvasNode[];
  onClose: () => void;
  onApprove: (diffId: string) => void;
  onRequestChanges: (diffId: string, note?: string) => void;
  onAddComment: (diffId: string, text: string, lineNumber?: number) => void;
  onResolveComment: (diffId: string, commentId: string) => void;
}

export const DiffModal: React.FC<DiffModalProps> = ({
  diff,
  nodes,
  onClose,
  onApprove,
  onRequestChanges,
  onAddComment,
  onResolveComment,
}) => {
  const [selectedLine, setSelectedLine] = useState<number | null>(null);
  const [draftComment, setDraftComment] = useState('');
  const [revisionNote, setRevisionNote] = useState('');
  const [viewFor, setViewFor] = useState<{ id: string; mode: 'preview' | 'diff' } | null>(null);

  if (!diff) return null;

  // Each output opens rendered by file type; only real code changes open on the diff.
  const mode =
    viewFor?.id === diff.id
      ? viewFor.mode
      : prefersDiff(outputKind(diff.filePath), diff.lines)
        ? 'diff'
        : 'preview';

  const additions = diff.lines.filter((l) => l.type === 'add').length;
  const removals = diff.lines.filter((l) => l.type === 'remove').length;

  const submitComment = (e: React.FormEvent) => {
    e.preventDefault();
    if (!draftComment.trim()) return;
    onAddComment(diff.id, draftComment, selectedLine ?? undefined);
    setDraftComment('');
    setSelectedLine(null);
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-4xl max-h-[86vh] rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl flex flex-col overflow-hidden"
      >
        {/* Modal Header */}
        <div className="px-6 py-4 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-4">
          <div className="min-w-0 space-y-0.5">
            <div className="flex items-center gap-2">
              <FileCode2 className="w-4 h-4 text-[#E05A47] shrink-0" />
              <h3 className="font-mono text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                {diff.filePath}
              </h3>
              <ShortIdBadge tag={formatMentionTag('o', getShortId(diff, 'diff'))} />
            </div>
            <div className="flex items-center gap-2 text-xs text-[#5B6270] dark:text-[#94A0B8]">
              <span>Authored by {diff.authorAgent}</span>
              <span aria-hidden="true">·</span>
              <span className="font-mono-tabular text-[#16A34A] dark:text-[#4ADE80]">
                +{additions}
              </span>
              <span className="font-mono-tabular text-[#DC2626] dark:text-[#F87171]">
                -{removals}
              </span>
              {mode === 'diff' && (
                <>
                  <span aria-hidden="true">·</span>
                  <span>Click any line to leave an inline review note</span>
                </>
              )}
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            aria-label="Close diff inspector"
            className="p-2 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Body Split: Code Diff + Review Thread */}
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-[1.4fr_1fr] divide-y lg:divide-y-0 lg:divide-x divide-[#ECEAE3] dark:divide-[#232A38]">
          {/* Output View: rendered preview or line diff */}
          <div className="overflow-y-auto p-5 bg-[#FAF9F7] dark:bg-[#0F1218]">
            <div className="flex items-start justify-between gap-3 mb-3">
              <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">{diff.summary}</p>
              {diff.lines.length > 0 && (
                <div className="inline-flex shrink-0 rounded-lg p-0.5 bg-[#ECEAE3] dark:bg-[#1E2430]">
                  {(['preview', 'diff'] as const).map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setViewFor({ id: diff.id, mode: m })}
                      className={`px-2.5 py-1 rounded-md text-xs font-medium cursor-pointer ${
                        mode === m
                          ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9]'
                          : 'text-[#5B6270] dark:text-[#94A0B8]'
                      }`}
                    >
                      {m === 'preview' ? 'Preview' : 'Changes'}
                    </button>
                  ))}
                </div>
              )}
            </div>
            {mode === 'preview' ? (
              <div className="rounded-xl border border-[#E5E2D9] dark:border-[#242C3B] bg-white dark:bg-[#141821] p-5">
                <OutputPreview output={diff} siblings={nodes} />
              </div>
            ) : (
            <div className="rounded-xl border border-[#E5E2D9] dark:border-[#242C3B] bg-white dark:bg-[#141821] overflow-hidden font-mono text-xs leading-6">
              {diff.lines.map((line) => {
                const isSelected = selectedLine === line.lineNumber;
                const tone =
                  line.type === 'add'
                    ? 'bg-[#16A34A]/10 dark:bg-[#22C55E]/15 text-[#14532D] dark:text-[#BBF7D0]'
                    : line.type === 'remove'
                      ? 'bg-[#DC2626]/10 dark:bg-[#EF4444]/15 text-[#7F1D1D] dark:text-[#FECACA]'
                      : 'text-[#374151] dark:text-[#CBD5E1]';

                return (
                  <div
                    key={line.id}
                    onClick={() =>
                      setSelectedLine((cur) =>
                        cur === line.lineNumber ? null : line.lineNumber
                      )
                    }
                    className={`flex items-start gap-3 px-3 py-0.5 cursor-pointer ${tone} ${
                      isSelected ? 'ring-1 ring-inset ring-[#E05A47]' : ''
                    }`}
                  >
                    <span className="w-7 text-right select-none text-[#8D93A0] dark:text-[#5B667D] tabular-nums shrink-0">
                      {line.lineNumber}
                    </span>
                    <span className="w-3 select-none font-semibold shrink-0">
                      {line.type === 'add' ? '+' : line.type === 'remove' ? '-' : ' '}
                    </span>
                    <span className="whitespace-pre-wrap break-all flex-1">{line.content}</span>
                  </div>
                );
              })}
            </div>
            )}
          </div>

          {/* Review Comments & Gate Controls */}
          <div className="flex flex-col min-h-0 p-5 space-y-4">
            <div className="flex items-center justify-between">
              <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                Review Thread
              </h4>
              <span className="text-xs font-mono-tabular text-[#5B6270] dark:text-[#94A0B8]">
                {diff.comments.length} {diff.comments.length === 1 ? 'note' : 'notes'}
              </span>
            </div>

            <div className="flex-1 overflow-y-auto space-y-2.5 pr-1">
              {diff.comments.length === 0 ? (
                <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                  No comments yet. Click a line on the left or write a general review note below.
                </p>
              ) : (
                diff.comments.map((cmt) => (
                  <div
                    key={cmt.id}
                    className="p-3 rounded-lg bg-[#F7F6F3] dark:bg-[#1B202C] space-y-1.5"
                  >
                    <div className="flex items-center justify-between text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                      <span>
                        <strong className="text-[#14171F] dark:text-[#F1F4F9]">{cmt.author}</strong>
                        {cmt.lineNumber ? ` · Line ${cmt.lineNumber}` : ''} · {cmt.createdAt}
                      </span>
                      <button
                        type="button"
                        onClick={() => onResolveComment(diff.id, cmt.id)}
                        className="font-medium hover:text-[#16A34A] cursor-pointer"
                      >
                        {cmt.resolved ? 'Reopen' : 'Resolve'}
                      </button>
                    </div>
                    <p
                      className={`text-xs leading-relaxed ${
                        cmt.resolved
                          ? 'line-through text-[#8D93A0]'
                          : 'text-[#1E2430] dark:text-[#E2E8F0]'
                      }`}
                    >
                      {cmt.text}
                    </p>
                  </div>
                ))
              )}
            </div>

            <form onSubmit={submitComment} className="space-y-2">
              {selectedLine && (
                <div className="flex items-center justify-between text-[11px] text-[#E05A47]">
                  <span>Attaching note to Line {selectedLine}</span>
                  <button
                    type="button"
                    onClick={() => setSelectedLine(null)}
                    className="underline cursor-pointer"
                  >
                    Clear line
                  </button>
                </div>
              )}
              <div className="flex items-center gap-2">
                <input
                  value={draftComment}
                  onChange={(e) => setDraftComment(e.target.value)}
                  placeholder={
                    selectedLine ? `Comment on line ${selectedLine}...` : 'Add review comment...'
                  }
                  className="flex-1 text-xs px-3 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                />
                <button
                  type="submit"
                  className="px-3 py-2 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium cursor-pointer"
                >
                  <Send className="w-3.5 h-3.5" />
                </button>
              </div>
            </form>

            {/* Footer Revision / Status Controls */}
            <div className="pt-3 border-t border-[#ECEAE3] dark:border-[#232A38] space-y-2.5">
              {diff.reviewStatus === 'approved' && (
                <div className="flex items-center gap-2 text-xs font-medium text-[#16A34A] dark:text-[#4ADE80]">
                  <CheckCircle2 className="w-4 h-4" />
                  Artifact ready (no approval required)
                </div>
              )}
              <input
                value={revisionNote}
                onChange={(e) => setRevisionNote(e.target.value)}
                placeholder="Optional revision guidance for agent..."
                className="w-full text-xs px-3 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
              />
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => {
                    onRequestChanges(diff.id, revisionNote);
                    setRevisionNote('');
                    onClose();
                  }}
                  className="flex-1 inline-flex items-center justify-center gap-1.5 px-3 py-2 rounded-lg border border-[#E5E2D9] dark:border-[#2C3547] text-xs font-medium text-[#14171F] dark:text-[#E2E8F0] hover:border-[#DC2626] hover:text-[#DC2626] transition-colors cursor-pointer"
                >
                  <RotateCcw className="w-3.5 h-3.5" />
                  Request Changes
                </button>
                {diff.reviewStatus !== 'approved' && (
                  <button
                    type="button"
                    onClick={() => {
                      onApprove(diff.id);
                      onClose();
                    }}
                    className="flex-1 inline-flex items-center justify-center gap-1.5 px-3 py-2 rounded-lg bg-[#16A34A] hover:bg-[#15803D] text-white text-xs font-medium transition-colors cursor-pointer"
                  >
                    <Check className="w-3.5 h-3.5" />
                    Approve
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
