import React, { useEffect, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  FolderGit2,
  Hourglass,
  Laptop,
  Send,
  Terminal,
  Wrench,
  X,
} from 'lucide-react';
import { AgentNode, Skill } from '../types/board';
import { formatPodUsage } from '../lib/podUsage';
import { formatMentionTag, getShortId } from '../lib/shortId';
import { AttachButton, AttachmentChips, useAttachments } from './AttachmentComposer';
import { ChatMarkdown } from './ChatMarkdown';
import { MemberAvatar } from './MemberAvatar';
import { ShortIdBadge } from './ShortIdBadge';

interface AgentInspectorModalProps {
  agent: AgentNode | null;
  skills: Skill[];
  onClose: () => void;
  workspaceId: string;
  attachmentsEnabled: boolean;
  onSendToAgent: (agentId: string, text: string, attachmentIds: string[]) => void;
  onSteerViaOrchestrator: (message: string) => void;
}

export const AgentInspectorModal: React.FC<AgentInspectorModalProps> = ({
  agent,
  skills,
  workspaceId,
  attachmentsEnabled,
  onSendToAgent,
  onClose,
  onSteerViaOrchestrator,
}) => {
  const [steerNote, setSteerNote] = useState('');
  const attachments = useAttachments({
    workspaceId,
    source: 'agent_chat',
    enabled: attachmentsEnabled && Boolean(agent),
  });
  const clearAttachments = attachments.clear;
  // Pending files belong to one pod; drop them when another pod is inspected or the modal closes.
  useEffect(() => clearAttachments, [agent?.id, clearAttachments]);

  if (!agent) return null;

  const equippedSkills = (agent.equippedSkillIds ?? [])
    .map((id) => skills.find((s) => s.id === id))
    .filter((s): s is Skill => Boolean(s));

  const handleSteer = (e: React.FormEvent) => {
    e.preventDefault();
    if (attachments.uploading) return;
    if (attachments.ids.length > 0) {
      onSendToAgent(agent.id, steerNote, attachments.ids);
      attachments.clear();
    } else if (steerNote.trim()) {
      onSteerViaOrchestrator(`Steer ${agent.persona}: ${steerNote.trim()}`);
    } else {
      return;
    }
    setSteerNote('');
    onClose();
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-3xl max-h-[84vh] rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl flex flex-col overflow-hidden"
      >
        {/* Header */}
        <div className="px-6 py-4 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-4">
          <div className="flex items-center gap-3 min-w-0">
            <MemberAvatar
              name={agent.persona}
              avatarUrl={agent.avatarUrl}
              monogram={agent.monogram}
              accentHex={agent.accentHex || '#E05A47'}
              className="w-9 h-9 rounded-lg"
            />
            <div className="min-w-0">
              <div className="flex items-center gap-2 min-w-0">
                <h3 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                  {agent.persona}
                  {agent.roleLabel ? ` · ${agent.roleLabel}` : ''} — {agent.title}
                </h3>
                <ShortIdBadge tag={formatMentionTag('t', getShortId(agent, 'agent'))} />
              </div>
              <div className="flex flex-wrap items-center gap-2 text-xs text-[#5B6270] dark:text-[#94A0B8]">
                <span className="inline-flex items-center gap-1">
                  <Laptop className="w-3 h-3" />
                  {agent.deviceName || 'Local Hub'}
                </span>
                <span aria-hidden="true">·</span>
                <span className="inline-flex items-center gap-1 font-mono">
                  <FolderGit2 className="w-3 h-3" />
                  {agent.workingDir || '~/workspace'}
                </span>
                <span aria-hidden="true">·</span>
                <span className="font-mono text-[#14171F] dark:text-[#E2E8F0]">
                  {agent.cliRuntime || 'Agent CLI'}
                  {agent.model ? ` · ${agent.model}` : ''}
                  {agent.effortLevel ? ` · Effort: ${agent.effortLevel.toUpperCase()}` : ''}
                  {agent.sessionId ? ` · Session ${agent.sessionId.slice(0, 8)}` : ''}
                </span>
                {formatPodUsage(agent.usage) && (
                  <>
                    <span aria-hidden="true">·</span>
                    <span className="font-mono" title="Token use and cost at API rates, all runs">
                      {formatPodUsage(agent.usage)}
                    </span>
                  </>
                )}
              </div>
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            aria-label="Close inspector"
            className="p-2 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 min-h-0 overflow-y-auto p-6 space-y-5">
          {/* Status Alert Banner (Error / Stuck / Waiting) */}
          {agent.status === 'error' && (
            <div className="p-3.5 rounded-xl bg-[#FEF2F2] dark:bg-[#2A161A] border border-[#DC2626]/35 flex items-start gap-2.5 text-xs text-[#B91C1C] dark:text-[#FCA5A5]">
              <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
              <div className="space-y-0.5 min-w-0">
                <div className="font-semibold">Agent encountered an error</div>
                <div className="break-words">{agent.errorMessage || agent.waitingOn || 'Process exited with an error.'}</div>
              </div>
            </div>
          )}
          {agent.status === 'stuck' && (
            <div className="p-3.5 rounded-xl bg-[#FFF7ED] dark:bg-[#2B1B12] border border-[#EA580C]/35 flex items-start gap-2.5 text-xs text-[#C2410C] dark:text-[#FDBA74]">
              <Hourglass className="w-4 h-4 shrink-0 mt-0.5 animate-pulse" />
              <div className="space-y-0.5 min-w-0">
                <div className="font-semibold">Agent may be stuck</div>
                <div>{agent.waitingOn || 'No CLI activity received for over 5 minutes. Check the CLI stream below or steer/disband via Orchestrator.'}</div>
              </div>
            </div>
          )}
          {(agent.status === 'queued' || agent.status === 'paused' || agent.status === 'needs_you') && agent.waitingOn && (
            <div className="p-3.5 rounded-xl bg-[#FFFBEB] dark:bg-[#261E11] border border-[#D97706]/35 flex items-start gap-2.5 text-xs text-[#B45309] dark:text-[#FCD34D]">
              <Clock className="w-4 h-4 shrink-0 mt-0.5" />
              <div className="space-y-0.5 min-w-0">
                <div className="font-semibold">Currently waiting</div>
                <div>{agent.waitingOn}</div>
              </div>
            </div>
          )}

          {/* Pod Description */}
          {agent.summary && agent.summary.trim() !== '' && (
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
                Description
              </div>
              <div className="p-3.5 rounded-xl bg-[#FAF9F6] dark:bg-[#10141C] border border-[#E5E2D9] dark:border-[#283040] text-xs text-[#14171F] dark:text-[#E2E8F0] leading-relaxed whitespace-pre-wrap break-words">
                {agent.summary}
              </div>
            </div>
          )}

          {/* Attached Persona & Equipped Skills */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div className="space-y-1">
              <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
                Attached Library Persona
              </div>
              <div className="text-xs text-[#14171F] dark:text-[#E2E8F0]">
                {agent.personaName || 'Custom member instructions'}
              </div>
            </div>
            <div className="space-y-1">
              <div className="flex items-center gap-1.5 text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
                <Wrench className="w-3.5 h-3.5" />
                Attached Library Skills
              </div>
              <div className="text-xs text-[#14171F] dark:text-[#E2E8F0]">
                {equippedSkills.length > 0
                  ? equippedSkills.map((s) => `${s.name} (${s.category})`).join(' · ')
                  : 'Default workspace instructions'}
              </div>
            </div>
          </div>

          {/* Owned Paths */}
          {agent.ownedPaths && agent.ownedPaths.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
                Owned File Scope
              </div>
              <div className="flex flex-wrap gap-1.5">
                {agent.ownedPaths.map((p) => (
                  <span
                    key={p}
                    className="px-2 py-0.5 rounded-md bg-[#F2F0EB] dark:bg-[#1E2430] border border-[#E5E2D9] dark:border-[#2C3548] font-mono text-[11px] text-[#14171F] dark:text-[#E2E8F0]"
                  >
                    {p}
                  </span>
                ))}
              </div>
            </div>
          )}

          {/* Modified Files */}
          {agent.modifiedFiles && agent.modifiedFiles.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
                Modified Files ({agent.modifiedFiles.length})
              </div>
              <div className="flex flex-wrap gap-1.5">
                {agent.modifiedFiles.map((p) => (
                  <span
                    key={p}
                    className="px-2 py-0.5 rounded-md bg-[#ECFDF5] dark:bg-[#11241B] border border-[#16A34A]/25 font-mono text-[11px] text-[#15803D] dark:text-[#86EFAC]"
                  >
                    {p}
                  </span>
                ))}
              </div>
            </div>
          )}

          {/* Final Result Summary */}
          {agent.resultSummary && (
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
                Result Summary
              </div>
              <div className="p-3.5 rounded-xl bg-[#F7F6F2] dark:bg-[#10141C] border border-[#E5E2D9] dark:border-[#283040] text-xs text-[#14171F] dark:text-[#E2E8F0] leading-relaxed max-h-48 overflow-y-auto">
                <ChatMarkdown text={agent.resultSummary} />
              </div>
            </div>
          )}

          {/* Checklist */}
          <div className="space-y-2">
            <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">
              Execution Checklist
            </div>
            <div className="space-y-1.5">
              {agent.steps.map((step) => (
                <div
                  key={step.id}
                  className="flex items-center gap-2 text-xs text-[#14171F] dark:text-[#E2E8F0]"
                >
                  <CheckCircle2
                    className={`w-4 h-4 shrink-0 ${
                      step.done ? 'text-[#16A34A]' : 'text-[#CBC7BC] dark:text-[#333C4F]'
                    }`}
                  />
                  <span className={step.done ? 'line-through opacity-60' : ''}>
                    {step.label}
                  </span>
                </div>
              ))}
            </div>
          </div>

          {/* Simulated Remote Client CLI Terminal */}
          <div className="space-y-2">
            <div className="flex items-center justify-between text-xs text-[#5B6270] dark:text-[#94A0B8]">
              <span className="inline-flex items-center gap-1.5 font-medium">
                <Terminal className="w-3.5 h-3.5" />
                Remote Client CLI Stream ({agent.deviceName || 'Hub'})
              </span>
              <span className="font-mono-tabular text-[11px]">
                {agent.filesTouched} files touched
              </span>
            </div>
            <div className="rounded-xl bg-[#0F1218] border border-[#242B3A] p-4 font-mono text-xs space-y-1.5 max-h-56 overflow-y-auto">
              {(agent.terminalLines ?? []).length === 0 ? (
                <div className="text-[#94A0B8]">Waiting for remote CLI output...</div>
              ) : (
                (agent.terminalLines ?? []).map((line) => (
                  <div key={line.id} className="flex items-start gap-2.5 leading-relaxed">
                    <span className="text-[#5B667D] tabular-nums shrink-0">{line.time}</span>
                    <span
                      className={
                        line.kind === 'cmd'
                          ? 'text-[#E2E8F0] font-semibold'
                          : line.kind === 'ok'
                            ? 'text-[#4ADE80]'
                            : line.kind === 'warn'
                              ? 'text-[#FBBF24]'
                              : line.kind === 'patch'
                                ? 'text-[#60A5FA]'
                                : 'text-[#94A0B8]'
                      }
                    >
                      {line.text}
                    </span>
                  </div>
                ))
              )}
            </div>
          </div>
        </div>

        {/* Footer: steer via Orchestrator, or message the pod directly with attachments */}
        <form
          onSubmit={handleSteer}
          className="px-6 py-4 border-t border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F7] dark:bg-[#10141C] space-y-2"
        >
          <AttachmentChips items={attachments.items} onRemove={attachments.remove} />
          <div {...attachments.dropProps} className="flex items-center gap-2">
            {attachmentsEnabled && <AttachButton onFiles={attachments.addFiles} />}
            <input
              value={steerNote}
              onChange={(e) => setSteerNote(e.target.value)}
              onPaste={attachments.onPaste}
              placeholder={`Tell Orchestrator how to steer ${agent.persona} (e.g. "add retry test for 504s")...`}
              className="flex-1 text-xs px-3 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
            />
            <button
              type="submit"
              disabled={(!steerNote.trim() && attachments.ids.length === 0) || attachments.uploading}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-40 text-white text-xs font-medium whitespace-nowrap cursor-pointer"
            >
              <Send className="w-3.5 h-3.5" />
              {attachments.ids.length > 0 ? 'Send to agent' : 'Steer via Orchestrator'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
