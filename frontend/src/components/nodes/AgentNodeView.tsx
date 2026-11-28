import React from 'react';
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  Clock,
  Hourglass,
  Laptop,
  Pause,
  RefreshCw,
  ShieldAlert,
  Terminal,
} from 'lucide-react';
import { AgentNode, AgentStatus, Skill } from '../../types/board';
import { formatMentionTag, getShortId } from '../../lib/shortId';
import { MemberAvatar } from '../MemberAvatar';
import { ShortIdBadge } from '../ShortIdBadge';
import { BrowserPane } from '../browser/BrowserPane';
import { useBrowserSession } from '../../lib/browser/store';

interface AgentNodeViewProps {
  node: AgentNode;
  workspaceId: string;
  skills: Skill[];
  waitingSummary?: string;
  selected: boolean;
  onOpenGate: () => void;
  onInspectPod: () => void;
}

function formatEstimate(estimatedSeconds?: number, elapsedSeconds = 0, status?: AgentStatus): string {
  if (!estimatedSeconds || estimatedSeconds <= 0 || status === 'done' || status === 'approved') {
    return '';
  }
  const remaining = Math.max(0, estimatedSeconds - elapsedSeconds);
  const mins = Math.max(1, Math.round((remaining > 0 ? remaining : estimatedSeconds) / 60));
  if (elapsedSeconds > 0 && remaining > 0) {
    return ` · ~${mins}m left`;
  }
  if (elapsedSeconds >= estimatedSeconds) {
    return ` · est ${Math.max(1, Math.round(estimatedSeconds / 60))}m`;
  }
  return ` · est ~${mins}m`;
}

function formatDuration(seconds: number, status: AgentStatus): string {
  if (seconds <= 0) {
    if (status === 'running' || status === 'revising') return 'Starting…';
    if (status === 'error') return 'Failed';
    if (status === 'paused') return 'Paused';
    return 'Queued';
  }
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return m > 0 ? `${m}m ${String(s).padStart(2, '0')}s` : `${s}s`;
}

function getStatusInfo(status: AgentStatus): {
  label: string;
  colorClass: string;
  icon: React.ReactNode;
} {
  switch (status) {
    case 'running':
      return {
        label: 'Running',
        colorClass: 'text-[#2563EB] dark:text-[#60A5FA]',
        icon: <RefreshCw className="w-3.5 h-3.5 animate-spin" />,
      };
    case 'revising':
      return {
        label: 'Revising',
        colorClass: 'text-[#D97706] dark:text-[#FBBF24]',
        icon: <RefreshCw className="w-3.5 h-3.5 animate-spin" />,
      };
    case 'error':
      return {
        label: 'Error',
        colorClass: 'text-[#DC2626] dark:text-[#F87171]',
        icon: <AlertTriangle className="w-3.5 h-3.5" />,
      };
    case 'stuck':
      return {
        label: 'Stuck',
        colorClass: 'text-[#EA580C] dark:text-[#FB923C]',
        icon: <Hourglass className="w-3.5 h-3.5 animate-pulse" />,
      };
    case 'needs_you':
      return {
        label: 'Needs You',
        colorClass: 'text-[#D97706] dark:text-[#FBBF24]',
        icon: <AlertCircle className="w-3.5 h-3.5" />,
      };
    case 'done':
    case 'approved':
      return {
        label: 'Completed',
        colorClass: 'text-[#16A34A] dark:text-[#4ADE80]',
        icon: <CheckCircle2 className="w-3.5 h-3.5" />,
      };
    case 'paused':
      return {
        label: 'Paused',
        colorClass: 'text-[#5B6270] dark:text-[#94A0B8]',
        icon: <Pause className="w-3.5 h-3.5" />,
      };
    case 'queued':
    default:
      return {
        label: 'Waiting',
        colorClass: 'text-[#5B6270] dark:text-[#94A0B8]',
        icon: <Clock className="w-3.5 h-3.5" />,
      };
  }
}

export const AgentNodeView: React.FC<AgentNodeViewProps> = ({
  node,
  workspaceId,
  skills,
  waitingSummary,
  selected,
  onOpenGate,
  onInspectPod,
}) => {
  const { session: browser } = useBrowserSession(node.id);
  const browserNeedsYou = browser?.state === 'awaiting_operator';
  const shortTag = formatMentionTag('t', getShortId(node, 'agent'));
  const statusInfo = getStatusInfo(node.status);
  const doneCount = node.steps.filter((s) => s.done).length;
  const totalSteps = node.steps.length;
  const progressPct = totalSteps > 0 ? Math.round((doneCount / totalSteps) * 100) : 0;
  const isCompact = node.height < 160;
  const accent = node.accentHex || '#E05A47';
  const monogram = node.monogram || node.persona.slice(0, 2).toUpperCase();
  const waitText = waitingSummary || node.waitingOn;
  const errorText = node.errorMessage;

  const primarySkill = (node.equippedSkillIds ?? [])
    .map((id) => skills.find((s) => s.id === id)?.name)
    .filter(Boolean)[0];

  const latestTerminal =
    node.terminalLines && node.terminalLines.length > 0
      ? node.terminalLines[node.terminalLines.length - 1]
      : undefined;
  const latestLog =
    node.logs && node.logs.length > 0 ? node.logs[node.logs.length - 1] : '';
  const isFinished = node.status === 'done' || node.status === 'approved';
  const isActive = node.status === 'running' || node.status === 'revising';
  const latestResponseText =
    (isFinished && node.resultSummary?.trim()) ||
    latestTerminal?.text?.trim() ||
    latestLog.trim() ||
    node.resultSummary?.trim() ||
    '';
  const latestResponseTime = latestTerminal?.time || node.lastActivityAt;

  return (
    <div
      className={`min-h-full w-full rounded-xl bg-white dark:bg-[#171B24] border flex flex-col justify-between p-4 shadow-[0_2px_10px_rgba(15,18,24,0.05)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.3)] transition-colors duration-150 ${selected
        ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
        : browserNeedsYou
          ? 'border-[#D97706] ring-2 ring-[#D97706]/40 animate-pulse-soft'
          : node.status === 'error'
          ? 'border-[#DC2626]/80 dark:border-[#EF4444]/75 ring-1 ring-[#DC2626]/15'
          : node.status === 'stuck'
            ? 'border-[#EA580C]/80 dark:border-[#FB923C]/70 ring-1 ring-[#EA580C]/15'
            : node.status === 'needs_you'
              ? 'border-[#D97706]/70 dark:border-[#F59E0B]/60'
              : 'border-[#E5E2D9] dark:border-[#283040]'
        }`}
    >
      <div className="space-y-2 min-h-0 flex-1 flex flex-col">
        {/* Top Header Row — Member Name, Role & Status */}
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 min-w-0">
            <MemberAvatar
              name={node.persona}
              avatarUrl={node.avatarUrl}
              monogram={monogram}
              accentHex={accent}
              className="w-6 h-6 rounded-md"
            />
            <div className="flex items-center gap-1.5 text-xs text-[#5B6270] dark:text-[#94A0B8] min-w-0 truncate">
              <span className="font-medium text-[#14171F] dark:text-[#F1F4F9] whitespace-nowrap">
                {node.persona}
              </span>
              {node.roleLabel && (
                <>
                  <span aria-hidden="true">·</span>
                  <span className="truncate">{node.roleLabel}</span>
                </>
              )}
            </div>
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            {browserNeedsYou && (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full bg-[#D97706] text-white text-[10px] font-semibold">
                <ShieldAlert className="w-3 h-3" aria-hidden="true" />
                Needs you
              </span>
            )}
            <ShortIdBadge tag={shortTag} />
            <div
              className={`inline-flex items-center gap-1 text-xs font-medium whitespace-nowrap ${statusInfo.colorClass}`}
            >
              {statusInfo.icon}
              <span>{statusInfo.label}</span>
            </div>
          </div>
        </div>

        {/* Client Device, Folder & Persona/Skill Line (Unboxed Metadata) */}
        {(node.deviceName || primarySkill || node.personaName) && (
          <div className="flex items-center gap-1.5 text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate">
            <Laptop className="w-3 h-3 shrink-0 opacity-75" />
            <span className="truncate font-mono">
              {node.deviceName || 'Hub'}
              {node.workingDir ? ` · ${node.workingDir.split('/').slice(-1)[0]}` : ''}
            </span>
            {(node.personaName || primarySkill) && !isCompact && (
              <>
                <span aria-hidden="true">·</span>
                <span className="truncate">{node.personaName || primarySkill}</span>
              </>
            )}
          </div>
        )}

        {/* Task Title */}
        <div>
          <h4 className="font-display text-sm font-semibold leading-snug text-[#14171F] dark:text-[#F1F4F9] truncate">
            {node.title}
          </h4>
          {!isCompact && (
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5 line-clamp-2">
              {node.summary}
            </p>
          )}
        </div>

        {/* Error / Stuck / Waiting Callout Banner */}
        {node.status === 'error' ? (
          <div
            title={errorText || waitText}
            className="px-2.5 py-1.5 rounded-lg bg-[#FEF2F2] dark:bg-[#2A161A] border border-[#DC2626]/30 text-[11px] text-[#B91C1C] dark:text-[#FCA5A5] flex items-center gap-1.5"
          >
            <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate font-medium">
              {errorText || waitText || 'Execution error — inspect session'}
            </span>
          </div>
        ) : node.status === 'stuck' ? (
          <div
            title={waitText}
            className="px-2.5 py-1.5 rounded-lg bg-[#FFF7ED] dark:bg-[#2B1B12] border border-[#EA580C]/35 text-[11px] text-[#C2410C] dark:text-[#FDBA74] flex items-center gap-1.5"
          >
            <Hourglass className="w-3.5 h-3.5 shrink-0 animate-pulse" />
            <span className="truncate font-medium">
              {waitText || 'Stuck — no output received recently'}
            </span>
          </div>
        ) : waitText &&
          (node.status === 'queued' || node.status === 'paused' || node.status === 'needs_you') ? (
          <div
            title={waitText}
            className="px-2.5 py-1.5 rounded-lg bg-[#FFFBEB] dark:bg-[#261E11] border border-[#D97706]/30 text-[11px] text-[#B45309] dark:text-[#FCD34D] flex items-center gap-1.5"
          >
            <Clock className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate font-medium">{waitText}</span>
          </div>
        ) : null}

        {browser && <BrowserPane workspaceId={workspaceId} podId={node.id} />}

        {/* Progress Bar & Full Step Checklist */}
        {(!isCompact || totalSteps > 0) && (
          <div className="space-y-1.5 flex-1">
            <div className="flex items-center justify-between text-[11px] text-[#5B6270] dark:text-[#94A0B8] font-mono-tabular">
              <span>
                Steps {doneCount}/{totalSteps} · {formatDuration(node.elapsedSeconds, node.status)}
                {formatEstimate(node.estimatedSeconds, node.elapsedSeconds, node.status)}
              </span>
              <span>{progressPct}%</span>
            </div>
            <div className="h-1.5 w-full rounded-full bg-[#ECEAE3] dark:bg-[#232A38] overflow-hidden">
              <div
                className={`h-full rounded-full transition-all duration-300 ${node.status === 'error'
                  ? 'bg-[#DC2626]'
                  : node.status === 'stuck'
                    ? 'bg-[#EA580C]'
                    : node.status === 'needs_you'
                      ? 'bg-[#D97706]'
                      : node.status === 'done' || node.status === 'approved'
                        ? 'bg-[#16A34A]'
                        : 'bg-[#2563EB]'
                  }`}
                style={{ width: `${progressPct}%` }}
              />
            </div>

            {node.steps.length > 0 && (
              <ul className="space-y-1 pt-0.5">
                {node.steps.map((step) => (
                  <li key={step.id} className="flex items-start gap-2 text-xs">
                    <span
                      className={`mt-0.5 w-3.5 h-3.5 rounded border inline-flex items-center justify-center shrink-0 ${step.done
                        ? 'bg-[#16A34A] border-[#16A34A] text-white'
                        : 'border-[#CBC7BC] dark:border-[#394256]'
                        }`}
                    >
                      {step.done && (
                        <svg width="9" height="9" viewBox="0 0 12 12" fill="none">
                          <path
                            d="M2.5 6.5L5 9L9.5 3.5"
                            stroke="currentColor"
                            strokeWidth="1.8"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                        </svg>
                      )}
                    </span>
                    <span
                      className={`leading-snug break-words ${step.done
                        ? 'line-through text-[#8D93A0] dark:text-[#636F85]'
                        : 'text-[#2D3340] dark:text-[#D5DCE8]'
                        }`}
                    >
                      {step.label}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {/* Live Latest Agent Response */}
        {(latestResponseText || isActive) && (
          <div
            title={latestResponseText}
            className="rounded-lg bg-[#FAF9F6] dark:bg-[#10141C] border border-[#ECEAE3] dark:border-[#232A38] px-2.5 py-2 space-y-1"
          >
            <div className="flex items-center justify-between gap-2 text-[10px] font-medium text-[#6E7583] dark:text-[#8692AA]">
              <span className="inline-flex items-center gap-1.5">
                <span
                  className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                    node.status === 'error'
                      ? 'bg-[#DC2626]'
                      : isActive
                        ? 'bg-[#2563EB] animate-pulse'
                        : isFinished
                          ? 'bg-[#16A34A]'
                          : 'bg-[#8D93A0]'
                  }`}
                />
                <span>{isFinished ? 'Latest summary' : 'Latest response'}</span>
              </span>
              {latestResponseTime && (
                <span className="font-mono-tabular opacity-80 shrink-0">
                  {latestResponseTime}
                </span>
              )}
            </div>
            <p className="text-[11px] leading-snug text-[#2D3340] dark:text-[#CBD5E1] font-mono break-words line-clamp-3 whitespace-pre-wrap">
              {latestResponseText || 'Waiting for agent response…'}
            </p>
          </div>
        )}
      </div>

      {/* Footer Actions — CLI Session & Effort Level */}
      <div
        className="pt-2.5 mt-2 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2"
        onPointerDown={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={onInspectPod}
          className="inline-flex items-center gap-1.5 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors whitespace-nowrap cursor-pointer"
        >
          <Terminal className="w-3.5 h-3.5" />
          <span>Inspect Session</span>
        </button>

        {node.status === 'error' ? (
          <button
            type="button"
            onClick={onInspectPod}
            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-[#DC2626] hover:bg-[#B91C1C] text-white text-xs font-medium transition-colors whitespace-nowrap shrink-0 cursor-pointer"
          >
            Inspect Error
          </button>
        ) : node.status === 'needs_you' ? (
          <button
            type="button"
            onClick={onOpenGate}
            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-[#D97706] hover:bg-[#B45309] text-white text-xs font-medium transition-colors whitespace-nowrap shrink-0 cursor-pointer"
          >
            Resolve in Inbox
          </button>
        ) : (
          <span className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] font-mono-tabular whitespace-nowrap truncate">
            {node.cliRuntime || 'Agent'}
            {node.model ? ` · ${node.model}` : ''}
            {node.effortLevel ? ` · ${node.effortLevel.toUpperCase()}` : ''}
          </span>
        )}
      </div>
    </div>
  );
};
