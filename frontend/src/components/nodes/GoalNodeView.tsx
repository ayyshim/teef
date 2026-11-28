import React from 'react';
import { Archive, CheckCircle2, Clock, GitBranch, Layers, MessageSquare } from 'lucide-react';
import { GoalNode } from '../../types/board';
import { formatMentionTag, getShortId } from '../../lib/shortId';
import { ShortIdBadge } from '../ShortIdBadge';

interface GoalNodeViewProps {
  node: GoalNode;
  selected: boolean;
  onSteerGoal: (promptSeed: string) => void;
  onCloseGoal: () => void;
}

export const GoalNodeView: React.FC<GoalNodeViewProps> = ({
  node,
  selected,
  onSteerGoal,
  onCloseGoal,
}) => {
  const statusMeta =
    node.status === 'complete'
      ? { label: 'All pods complete', color: 'text-[#16A34A] dark:text-[#4ADE80]' }
      : {
          label: `${node.spawnedTaskIds.length} pods wired by Orchestrator`,
          color: 'text-[#2563EB] dark:text-[#60A5FA]',
        };

  const shortTag = formatMentionTag('g', getShortId(node, 'goal'));

  return (
    <div
      className={`h-full w-full rounded-xl bg-white dark:bg-[#171B24] border flex flex-col justify-between p-4 shadow-[0_2px_10px_rgba(15,18,24,0.05)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.3)] transition-colors duration-150 ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
          : 'border-[#E5E2D9] dark:border-[#283040]'
      }`}
    >
      <div className="space-y-2.5 min-h-0 flex-1 flex flex-col">
        <div className="flex items-center justify-between gap-2 text-xs text-[#5B6270] dark:text-[#94A0B8]">
          <div className="flex items-center gap-1.5 min-w-0">
            <Layers className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />
            <span className="font-medium text-[#14171F] dark:text-[#F1F4F9] whitespace-nowrap">
              Goal
            </span>
            <ShortIdBadge tag={shortTag} />
            <span aria-hidden="true">·</span>
            <span className={`font-medium truncate ${statusMeta.color}`}>
              {statusMeta.label}
            </span>
          </div>
          {node.status === 'complete' ? (
            <CheckCircle2 className="w-4 h-4 text-[#16A34A] dark:text-[#4ADE80] shrink-0" />
          ) : node.estimatedSeconds && node.estimatedSeconds > 0 ? (
            <span className="inline-flex items-center gap-1 font-mono-tabular text-[11px] text-[#5B6270] dark:text-[#94A0B8] shrink-0">
              <Clock className="w-3 h-3" />
              ~{Math.max(1, Math.round(node.estimatedSeconds / 60))}m
            </span>
          ) : null}
        </div>

        <div className="space-y-1.5 flex-1 overflow-hidden">
          <h4 className="font-display text-[15px] font-semibold leading-snug text-[#14171F] dark:text-[#F1F4F9]">
            {node.title}
          </h4>
          <p className="text-xs leading-relaxed text-[#5B6270] dark:text-[#94A0B8] line-clamp-4">
            {node.prompt}
          </p>
        </div>
      </div>

      <div
        className="pt-3 mt-2 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2"
        onPointerDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-1.5 text-[11px] font-mono-tabular text-[#5B6270] dark:text-[#94A0B8] min-w-0">
          <GitBranch className="w-3.5 h-3.5 shrink-0" />
          <span className="truncate">{node.targetBranch}</span>
        </div>

        <div className="flex items-center gap-3 shrink-0">
          <button
            type="button"
            onClick={onCloseGoal}
            title="Close & archive goal to keep canvas clean (browsable in History)"
            className="inline-flex items-center gap-1 text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap cursor-pointer"
          >
            <Archive className="w-3 h-3" />
            Close
          </button>

          <button
            type="button"
            onClick={() => onSteerGoal(`Steer "${node.title}": `)}
            className="inline-flex items-center gap-1 text-xs font-medium text-[#E05A47] hover:text-[#C94937] dark:hover:text-[#F07B69] transition-colors whitespace-nowrap cursor-pointer"
          >
            <MessageSquare className="w-3 h-3" />
            Steer
          </button>
        </div>
      </div>
    </div>
  );
};
