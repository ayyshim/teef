import React, { useState } from 'react';
import {
  Check,
  CheckCircle2,
  FileCode2,
  Maximize2,
  MessageSquare,
  RotateCcw,
  Send,
} from 'lucide-react';
import { DiffNode } from '../../types/board';
import { outputKind, prefersDiff } from '../../lib/output/registry';
import { formatMentionTag, getShortId } from '../../lib/shortId';
import { OutputPreview } from '../output';
import { ShortIdBadge } from '../ShortIdBadge';

interface DiffNodeViewProps {
  node: DiffNode;
  selected: boolean;
  onApprove: () => void;
  onRequestChanges: (note?: string) => void;
  onAddComment: (text: string, lineNumber?: number) => void;
  onToggleResolveComment: (commentId: string) => void;
  onExpandModal: () => void;
}

export const DiffNodeView: React.FC<DiffNodeViewProps> = ({
  node,
  selected,
  onApprove,
  onRequestChanges,
  onAddComment,
  onToggleResolveComment,
  onExpandModal,
}) => {
  const [activeLine, setActiveLine] = useState<number | null>(null);
  const [commentText, setCommentText] = useState('');
  const [showComments, setShowComments] = useState(node.comments.length > 0);

  const additions = node.lines.filter((l) => l.type === 'add').length;
  const removals = node.lines.filter((l) => l.type === 'remove').length;
  const openComments = node.comments.filter((c) => !c.resolved).length;
  const showDiff = prefersDiff(outputKind(node.filePath), node.lines);

  const statusLabel =
    node.reviewStatus === 'approved'
      ? { text: 'Output', color: 'text-[#0D9488] dark:text-[#2DD4BF]' }
      : node.reviewStatus === 'changes_requested'
        ? { text: 'Revision requested', color: 'text-[#DC2626] dark:text-[#F87171]' }
        : { text: 'Review', color: 'text-[#D97706] dark:text-[#FBBF24]' };

  const handleSubmitComment = (e: React.FormEvent) => {
    e.preventDefault();
    if (!commentText.trim()) return;
    onAddComment(commentText, activeLine ?? undefined);
    setCommentText('');
    setActiveLine(null);
    setShowComments(true);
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
      <div className="space-y-1.5">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            <FileCode2 className="w-3.5 h-3.5 text-[#5B6270] dark:text-[#94A0B8] shrink-0" />
            <span className="font-mono text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
              {node.filePath}
            </span>
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            <ShortIdBadge tag={formatMentionTag('o', getShortId(node, 'diff'))} />
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onExpandModal}
              title="Expand full diff inspector"
              className="p-1 rounded hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors shrink-0 cursor-pointer"
            >
              <Maximize2 className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        {/* Unboxed Metadata Row */}
        <div className="flex items-center justify-between gap-2 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
          <div className="flex items-center gap-1.5 truncate">
            <span>{node.authorAgent}</span>
            <span aria-hidden="true">·</span>
            <span className="font-mono-tabular text-[#16A34A] dark:text-[#4ADE80]">+{additions}</span>
            <span className="font-mono-tabular text-[#DC2626] dark:text-[#F87171]">-{removals}</span>
          </div>
          <span className={`font-medium whitespace-nowrap ${statusLabel.color}`}>
            {statusLabel.text}
          </span>
        </div>
      </div>

      {/* Output rendered by file type; real code changes keep the diff (click any line to annotate) */}
      <div
        onPointerDown={(e) => e.stopPropagation()}
        className="mt-2.5 flex-1 min-h-0 overflow-y-auto rounded-lg border border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F7] dark:bg-[#0F1218] font-mono text-[11px] leading-[1.55]"
      >
        {!showDiff ? (
          <div className="p-3 font-sans">
            <OutputPreview output={node} compact onOpen={onExpandModal} />
          </div>
        ) : node.lines.map((line) => {
          const lineComments = node.comments.filter((c) => c.lineNumber === line.lineNumber);
          const isCommenting = activeLine === line.lineNumber;
          const rowTone =
            line.type === 'add'
              ? 'bg-[#16A34A]/10 dark:bg-[#22C55E]/15 text-[#14532D] dark:text-[#BBF7D0]'
              : line.type === 'remove'
                ? 'bg-[#DC2626]/10 dark:bg-[#EF4444]/15 text-[#7F1D1D] dark:text-[#FECACA]'
                : 'text-[#374151] dark:text-[#B5C0D4]';

          return (
            <div key={line.id}>
              <div
                onClick={() =>
                  setActiveLine((cur) => (cur === line.lineNumber ? null : line.lineNumber))
                }
                title="Click line to add inline review comment"
                className={`group flex items-start gap-2 px-2 py-0.5 cursor-pointer hover:brightness-95 dark:hover:brightness-110 ${rowTone}`}
              >
                <span className="w-6 text-right select-none text-[#8D93A0] dark:text-[#5B667D] tabular-nums shrink-0">
                  {line.lineNumber}
                </span>
                <span className="w-3 select-none shrink-0 font-semibold">
                  {line.type === 'add' ? '+' : line.type === 'remove' ? '-' : ' '}
                </span>
                <span className="whitespace-pre overflow-x-hidden text-ellipsis flex-1">
                  {line.content}
                </span>
                {lineComments.length > 0 && (
                  <span className="text-[10px] font-sans font-medium text-[#E05A47] shrink-0">
                    {lineComments.length} note
                  </span>
                )}
              </div>

              {isCommenting && (
                <form
                  onSubmit={handleSubmitComment}
                  className="flex items-center gap-1.5 px-2.5 py-1.5 bg-white dark:bg-[#171B24] border-y border-[#E5E2D9] dark:border-[#283040]"
                >
                  <input
                    autoFocus
                    value={commentText}
                    onChange={(e) => setCommentText(e.target.value)}
                    placeholder={`Comment on line ${line.lineNumber}...`}
                    className="flex-1 bg-transparent font-sans text-xs text-[#14171F] dark:text-[#F1F4F9] outline-none placeholder:text-[#8D93A0]"
                  />
                  <button
                    type="submit"
                    className="p-1 rounded bg-[#E05A47] text-white hover:bg-[#C94937] cursor-pointer"
                  >
                    <Send className="w-3 h-3" />
                  </button>
                </form>
              )}
            </div>
          );
        })}
      </div>

      {/* Inline Comment Preview List */}
      {showComments && node.comments.length > 0 && (
        <div
          onPointerDown={(e) => e.stopPropagation()}
          className="mt-2 space-y-1 max-h-[68px] overflow-y-auto pr-1"
        >
          {node.comments.map((cmt) => (
            <div
              key={cmt.id}
              className="flex items-start justify-between gap-2 text-[11px] px-2 py-1 rounded bg-[#F7F6F3] dark:bg-[#1E2430]"
            >
              <div className="min-w-0">
                <span className="font-medium text-[#14171F] dark:text-[#F1F4F9]">
                  {cmt.author}
                </span>
                {cmt.lineNumber && (
                  <span className="font-mono-tabular text-[#5B6270] dark:text-[#94A0B8] ml-1">
                    L{cmt.lineNumber}
                  </span>
                )}
                <span className="mx-1 text-[#8D93A0]">·</span>
                <span
                  className={
                    cmt.resolved
                      ? 'line-through text-[#8D93A0] dark:text-[#636F85]'
                      : 'text-[#2D3340] dark:text-[#D5DCE8]'
                  }
                >
                  {cmt.text}
                </span>
              </div>
              <button
                type="button"
                onClick={() => onToggleResolveComment(cmt.id)}
                title={cmt.resolved ? 'Reopen note' : 'Mark resolved'}
                className="text-[10px] font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#16A34A] shrink-0 cursor-pointer"
              >
                {cmt.resolved ? 'Reopen' : 'Resolve'}
              </button>
            </div>
          ))}
        </div>
      )}

      {/* Footer Actions */}
      <div
        className="pt-2.5 mt-2 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2"
        onPointerDown={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={() => {
            if (node.comments.length > 0) {
              setShowComments((v) => !v);
            } else if (showDiff) {
              setActiveLine(node.lines[0]?.lineNumber ?? 1);
            } else {
              // Rendered previews have no lines to pin a note to, so annotate in the full viewer.
              onExpandModal();
            }
          }}
          className="inline-flex items-center gap-1.5 text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap cursor-pointer"
        >
          <MessageSquare className="w-3.5 h-3.5" />
          <span className="tabular-nums">
            {openComments > 0 ? `${openComments} open` : node.comments.length > 0 ? 'Notes' : 'Annotate'}
          </span>
        </button>

        <div className="flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={() => onRequestChanges()}
            className="inline-flex items-center gap-1 px-2 py-1 rounded-md border border-[#E5E2D9] dark:border-[#2C3547] text-xs font-medium text-[#5B6270] dark:text-[#CBD5E1] hover:border-[#DC2626] hover:text-[#DC2626] dark:hover:text-[#F87171] transition-colors whitespace-nowrap cursor-pointer"
          >
            <RotateCcw className="w-3 h-3" />
            Revise
          </button>
          {node.reviewStatus !== 'approved' ? (
            <button
              type="button"
              onClick={onApprove}
              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-[#16A34A] hover:bg-[#15803D] text-white text-xs font-medium transition-colors whitespace-nowrap cursor-pointer"
            >
              <Check className="w-3 h-3" />
              Approve
            </button>
          ) : (
            <span className="inline-flex items-center gap-1 text-xs font-medium text-[#16A34A] dark:text-[#4ADE80] whitespace-nowrap">
              <CheckCircle2 className="w-3.5 h-3.5" /> Ready
            </span>
          )}
        </div>
      </div>
    </div>
  );
};
