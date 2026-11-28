import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  Archive,
  Check,
  CheckCircle2,
  Clock,
  CornerDownRight,
  Crosshair,
  Download,
  FileCode2,
  FileText,
  Film,
  FolderOpen,
  History,
  Laptop,
  Layers,
  ListChecks,
  Maximize2,
  MessageSquareText,
  RotateCcw,
  Scale,
  Search,
  Terminal,
  User,
  X,
} from 'lucide-react';
import {
  ActivityItem,
  AgentNode,
  Board,
  ChatMessage,
  DiffNode,
  DiffReviewStatus,
  GoalNode,
} from '../types/board';
import { outputKind, prefersDiff } from '../lib/output/registry';
import { formatMentionTag, getShortId } from '../lib/shortId';
import { OutputPreview } from './output';
import { ShortIdBadge } from './ShortIdBadge';

export type ExplorerTab = 'goals' | 'outputs' | 'tasks' | 'timeline' | 'messages';
type GroupByMode = 'folder' | 'author' | 'status';
type PreviewMode = 'clean' | 'redline';

interface FilesExplorerModalProps {
  open: boolean;
  initialTab: ExplorerTab;
  board: Board;
  activeTeamName: string;
  onClose: () => void;
  onFocusNode: (nodeId: string) => void;
  onInspectDiff: (diffId: string) => void;
  onInspectAgent: (agentId: string) => void;
  onApproveDiff: (diffId: string) => void;
  onRequestChanges: (diffId: string, note?: string) => void;
  onCloseGoal: (goalId: string) => void;
  onReopenGoal: (archivedId: string) => void;
}

interface ScopedOutput {
  diff: DiffNode;
  archived: boolean;
  goalTitle?: string;
}

interface ScopedTask {
  agent: AgentNode;
  archived: boolean;
  goalTitle?: string;
}

function getArtifactIcon(filePath: string) {
  const lower = filePath.toLowerCase();
  if (lower.endsWith('.fountain') || lower.includes('scene') || lower.includes('shot')) {
    return <Film className="w-3.5 h-3.5 text-[#7C3AED] shrink-0" />;
  }
  if (lower.includes('brief') || lower.includes('precedent') || lower.includes('contract')) {
    return <Scale className="w-3.5 h-3.5 text-[#2563EB] shrink-0" />;
  }
  if (lower.endsWith('.ts') || lower.endsWith('.tsx') || lower.endsWith('.js') || lower.endsWith('.py')) {
    return <FileCode2 className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />;
  }
  return <FileText className="w-3.5 h-3.5 text-[#0D9488] shrink-0" />;
}

function statusLabel(status: DiffReviewStatus) {
  if (status === 'approved') return { text: 'Approved', cls: 'text-[#16A34A] dark:text-[#4ADE80]' };
  if (status === 'changes_requested')
    return { text: 'Revisions Requested', cls: 'text-[#D97706] dark:text-[#FBBF24]' };
  return { text: 'Pending Review', cls: 'text-[#2563EB] dark:text-[#60A5FA]' };
}

function agentStatusMeta(status: AgentNode['status']) {
  switch (status) {
    case 'running':
      return { label: 'Running', bar: '#2563EB', text: 'text-[#2563EB] dark:text-[#60A5FA]' };
    case 'revising':
      return { label: 'Revising', bar: '#F97316', text: 'text-[#EA580C] dark:text-[#FB923C]' };
    case 'error':
      return { label: 'Error', bar: '#DC2626', text: 'text-[#DC2626] dark:text-[#F87171]' };
    case 'stuck':
      return { label: 'Stuck', bar: '#EA580C', text: 'text-[#EA580C] dark:text-[#FB923C]' };
    case 'needs_you':
    case 'waiting_human':
      return { label: 'Needs You', bar: '#EF4444', text: 'text-[#DC2626] dark:text-[#F87171]' };
    case 'done':
    case 'approved':
      return { label: 'Complete', bar: '#16A34A', text: 'text-[#16A34A] dark:text-[#4ADE80]' };
    case 'paused':
      return { label: 'Paused', bar: '#64748B', text: 'text-[#64748B] dark:text-[#94A3B8]' };
    default:
      return { label: 'Queued', bar: '#94A3B8', text: 'text-[#64748B] dark:text-[#94A3B8]' };
  }
}

function formatDuration(sec: number): string {
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return m > 0 ? `${m}m ${String(s).padStart(2, '0')}s` : `${s}s`;
}

export const FilesExplorerModal: React.FC<FilesExplorerModalProps> = ({
  open,
  initialTab,
  board,
  activeTeamName,
  onClose,
  onFocusNode,
  onInspectDiff,
  onInspectAgent,
  onApproveDiff,
  onRequestChanges,
  onCloseGoal,
  onReopenGoal,
}) => {
  const [tab, setTab] = useState<ExplorerTab>(initialTab);
  const [groupBy, setGroupBy] = useState<GroupByMode>('folder');
  const [outputScope, setOutputScope] = useState<'all' | 'live' | 'archived'>('all');
  const [statusFilter, setStatusFilter] = useState<'all' | DiffReviewStatus>('all');
  const [query, setQuery] = useState('');
  const [selectedOutputId, setSelectedOutputId] = useState<string | null>(null);
  const [previewFor, setPreviewFor] = useState<{ id: string; mode: PreviewMode } | null>(null);
  const [revisionNote, setRevisionNote] = useState('');
  const [showRevisionInput, setShowRevisionInput] = useState(false);

  // Tasks & Timeline filters
  const [taskQuery, setTaskQuery] = useState('');
  const [taskStatusFilter, setTaskStatusFilter] = useState<'all' | 'active' | 'blocked' | 'done'>('all');
  const [activityKindFilter, setActivityKindFilter] = useState<'all' | ActivityItem['kind']>('all');

  // Messages archive filters
  const [msgScope, setMsgScope] = useState<'all' | 'inquiry' | 'standalone'>('all');
  const [msgGoalFilter, setMsgGoalFilter] = useState<string>('all');
  const [msgQuery, setMsgQuery] = useState('');

  useEffect(() => {
    if (open) {
      setTab(initialTab);
    }
  }, [open, initialTab]);

  const activeGoals = useMemo(
    () => board.nodes.filter((n): n is GoalNode => n.type === 'goal'),
    [board.nodes]
  );
  const archivedGoals = board.archivedGoals ?? [];

  const liveAgents = useMemo(
    () => board.nodes.filter((n): n is AgentNode => n.type === 'agent'),
    [board.nodes]
  );
  const liveDiffs = useMemo(
    () => board.nodes.filter((n): n is DiffNode => n.type === 'diff'),
    [board.nodes]
  );

  // Combined outputs (live + closed goals)
  const allOutputs = useMemo<ScopedOutput[]>(() => {
    const live: ScopedOutput[] = liveDiffs.map((diff) => ({
      diff,
      archived: false,
      goalTitle: activeGoals[0]?.title,
    }));
    const closed: ScopedOutput[] = archivedGoals.flatMap((arch) =>
      arch.outputs.map((diff) => ({
        diff,
        archived: true,
        goalTitle: arch.goal.title,
      }))
    );
    return [...live, ...closed];
  }, [liveDiffs, archivedGoals, activeGoals]);

  // Combined tasks (live + closed goals)
  const allTasks = useMemo<ScopedTask[]>(() => {
    const live: ScopedTask[] = liveAgents.map((agent) => ({
      agent,
      archived: false,
      goalTitle: activeGoals.find((g) => g.spawnedTaskIds.includes(agent.id))?.title ?? activeGoals[0]?.title,
    }));
    const closed: ScopedTask[] = archivedGoals.flatMap((arch) =>
      arch.tasks.map((agent) => ({
        agent,
        archived: true,
        goalTitle: arch.goal.title,
      }))
    );
    return [...live, ...closed];
  }, [liveAgents, archivedGoals, activeGoals]);

  // Combined activities (deduplicated by id)
  const allActivities = useMemo<ActivityItem[]>(() => {
    const map = new Map<string, ActivityItem>();
    for (const a of board.activities) map.set(a.id, a);
    for (const arch of archivedGoals) {
      for (const a of arch.activities) {
        if (!map.has(a.id)) map.set(a.id, a);
      }
    }
    return Array.from(map.values());
  }, [board.activities, archivedGoals]);

  // Combined messages (deduplicated by id)
  const allMessages = useMemo<ChatMessage[]>(() => {
    const map = new Map<string, ChatMessage>();
    for (const arch of archivedGoals) {
      for (const m of arch.messages) map.set(m.id, m);
    }
    for (const m of board.chatMessages ?? []) map.set(m.id, m);
    return Array.from(map.values());
  }, [board.chatMessages, archivedGoals]);

  // Output filtering & grouping
  const filteredOutputs = useMemo(() => {
    const q = query.trim().toLowerCase();
    return allOutputs.filter((item) => {
      if (outputScope === 'live' && item.archived) return false;
      if (outputScope === 'archived' && !item.archived) return false;
      if (statusFilter !== 'all' && item.diff.reviewStatus !== statusFilter) return false;
      if (!q) return true;
      return (
        item.diff.filePath.toLowerCase().includes(q) ||
        item.diff.summary.toLowerCase().includes(q) ||
        item.diff.authorAgent.toLowerCase().includes(q) ||
        (item.diff.workingDir || '').toLowerCase().includes(q) ||
        (item.goalTitle || '').toLowerCase().includes(q)
      );
    });
  }, [allOutputs, outputScope, statusFilter, query]);

  const groupedOutputs = useMemo(() => {
    const map = new Map<string, ScopedOutput[]>();
    for (const item of filteredOutputs) {
      let key = 'Workspace Outputs';
      if (groupBy === 'folder') {
        key = item.diff.workingDir
          ? `${item.diff.deviceName || 'Device'} · ${item.diff.workingDir}`
          : item.diff.deviceName || 'Workspace Root';
      } else if (groupBy === 'author') {
        key = item.diff.authorAgent;
      } else {
        key = statusLabel(item.diff.reviewStatus).text;
      }
      const list = map.get(key) ?? [];
      list.push(item);
      map.set(key, list);
    }
    return Array.from(map.entries());
  }, [filteredOutputs, groupBy]);

  // Filtered tasks
  const filteredTasks = useMemo(() => {
    const q = taskQuery.trim().toLowerCase();
    return allTasks.filter(({ agent, goalTitle }) => {
      if (taskStatusFilter === 'active' && agent.status !== 'running' && agent.status !== 'revising') {
        return false;
      }
      if (taskStatusFilter === 'blocked' && agent.status !== 'needs_you') return false;
      if (taskStatusFilter === 'done' && agent.status !== 'done' && agent.status !== 'approved') {
        return false;
      }
      if (!q) return true;
      return (
        agent.persona.toLowerCase().includes(q) ||
        agent.title.toLowerCase().includes(q) ||
        (agent.roleLabel || '').toLowerCase().includes(q) ||
        (agent.cliRuntime || '').toLowerCase().includes(q) ||
        (goalTitle || '').toLowerCase().includes(q)
      );
    });
  }, [allTasks, taskQuery, taskStatusFilter]);

  // Timeline swimlane spans
  const timelineData = useMemo(() => {
    const maxSec = Math.max(
      180,
      ...allTasks.map((t, idx) => idx * 24 + Math.max(30, t.agent.elapsedSeconds))
    );
    const lanes = allTasks.map((t, idx) => {
      const startSec = t.archived ? 0 : Math.min(idx * 22, maxSec * 0.55);
      const durationSec = Math.max(24, t.agent.elapsedSeconds || 28);
      const endSec = Math.min(maxSec, startSec + durationSec);
      const startPct = (startSec / maxSec) * 100;
      const widthPct = Math.max(10, ((endSec - startSec) / maxSec) * 100);
      const doneSteps = t.agent.steps.filter((s) => s.done).length;
      const totalSteps = Math.max(1, t.agent.steps.length);
      return {
        ...t,
        startPct,
        widthPct,
        doneSteps,
        totalSteps,
      };
    });
    const totalComputeSec = allTasks.reduce((acc, t) => acc + t.agent.elapsedSeconds, 0);
    const blockedCount = allTasks.filter((t) => (t.agent.status === 'needs_you' || t.agent.status === 'waiting_human')).length;
    const completedSteps = allTasks.reduce(
      (acc, t) => acc + t.agent.steps.filter((s) => s.done).length,
      0
    );
    const totalStepsAll = allTasks.reduce((acc, t) => acc + t.agent.steps.length, 0);

    return { maxSec, lanes, totalComputeSec, blockedCount, completedSteps, totalStepsAll };
  }, [allTasks]);

  const filteredActivities = useMemo(() => {
    if (activityKindFilter === 'all') return allActivities;
    return allActivities.filter((a) => a.kind === activityKindFilter);
  }, [allActivities, activityKindFilter]);

  // Threaded messages grouping for Messages tab
  const goalOptions = useMemo(() => {
    const list: { id: string; title: string; closed: boolean }[] = [
      ...activeGoals.map((g) => ({ id: g.id, title: g.title, closed: false })),
      ...archivedGoals.map((a) => ({ id: a.goal.id, title: a.goal.title, closed: true })),
    ];
    return list;
  }, [activeGoals, archivedGoals]);

  const threadedMessages = useMemo(() => {
    const repliesByParent = new Map<string, ChatMessage[]>();
    const topLevel: ChatMessage[] = [];
    for (const m of allMessages) {
      if (m.parentMessageId) {
        const list = repliesByParent.get(m.parentMessageId) ?? [];
        list.push(m);
        repliesByParent.set(m.parentMessageId, list);
      } else {
        topLevel.push(m);
      }
    }

    const q = msgQuery.trim().toLowerCase();
    return topLevel
      .filter((msg) => {
        const replies = repliesByParent.get(msg.id) ?? [];
        const cat =
          msg.category ??
          (msg.intentTag === 'Inquiry'
            ? 'inquiry'
            : msg.goalId
              ? 'goal'
              : 'standalone');

        if (msgGoalFilter !== 'all' && msg.goalId !== msgGoalFilter) return false;
        if (msgScope === 'inquiry' && cat !== 'inquiry' && replies.length === 0) return false;
        if (msgScope === 'standalone' && cat !== 'standalone' && cat !== 'workspace') return false;

        if (!q) return true;
        return (
          msg.text.toLowerCase().includes(q) ||
          (msg.goalTitle || '').toLowerCase().includes(q) ||
          replies.some((r) => r.text.toLowerCase().includes(q))
        );
      })
      .map((msg) => ({ msg, replies: repliesByParent.get(msg.id) ?? [] }));
  }, [allMessages, msgGoalFilter, msgScope, msgQuery]);

  if (!open) return null;

  const activeOutputItem =
    filteredOutputs.find((o) => o.diff.id === selectedOutputId) ?? filteredOutputs[0] ?? null;

  // Each output opens rendered by file type; only real code changes open on the redline.
  const previewMode: PreviewMode = !activeOutputItem
    ? 'clean'
    : previewFor?.id === activeOutputItem.diff.id
      ? previewFor.mode
      : prefersDiff(outputKind(activeOutputItem.diff.filePath), activeOutputItem.diff.lines)
        ? 'redline'
        : 'clean';
  const setPreviewMode = (mode: PreviewMode) =>
    activeOutputItem && setPreviewFor({ id: activeOutputItem.diff.id, mode });

  const handleDownload = (artifact: DiffNode) => {
    const cleanText = artifact.lines
      .filter((l) => l.type !== 'remove')
      .map((l) => l.content)
      .join('\n');
    const blob = new Blob([cleanText], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = artifact.filePath.split('/').pop() || 'artifact.txt';
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-black/45 backdrop-blur-[2px] flex items-center justify-center p-4"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-6xl h-[86vh] rounded-2xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] shadow-2xl flex flex-col overflow-hidden"
      >
        {/* Top Modal Header + 5 Unified Workspace Explorer Tabs */}
        <div className="px-6 pt-4 pb-3 border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-center justify-between gap-4 shrink-0">
          <div>
            <h3 className="font-display text-base font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              Workspace Explorer &amp; History
            </h3>
            <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5 font-mono-tabular">
              {board.name} · {activeGoals.length} active &amp; {archivedGoals.length} closed goal
              {archivedGoals.length === 1 ? '' : 's'} · {allOutputs.length} outputs · {allTasks.length} tasks
            </p>
          </div>

          <div className="flex items-center gap-3">
            <div className="inline-flex items-center gap-1 p-1 rounded-xl bg-[#F2F0EB] dark:bg-[#0F1218]">
              {(
                [
                  { id: 'goals', label: 'Goals', count: activeGoals.length + archivedGoals.length, icon: Layers },
                  { id: 'outputs', label: 'Outputs', count: allOutputs.length, icon: FileCode2 },
                  { id: 'tasks', label: 'Tasks', count: allTasks.length, icon: ListChecks },
                  { id: 'timeline', label: 'Timeline', count: allActivities.length, icon: Activity },
                  { id: 'messages', label: 'Messages', count: allMessages.length, icon: MessageSquareText },
                ] as const
              ).map((item) => {
                const Icon = item.icon;
                const active = tab === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => setTab(item.id)}
                    className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors whitespace-nowrap cursor-pointer ${
                      active
                        ? 'bg-white dark:bg-[#1E2430] text-[#14171F] dark:text-[#F1F4F9] shadow-xs'
                        : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                    }`}
                  >
                    <Icon className="w-3.5 h-3.5" />
                    <span>{item.label}</span>
                    <span className="font-mono-tabular text-[11px] opacity-70">{item.count}</span>
                  </button>
                );
              })}
            </div>

            <button
              type="button"
              onClick={onClose}
              aria-label="Close workspace explorer"
              className="p-2 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* ==================== TAB 1: GOALS (ACTIVE + CLOSED ARCHIVE) ==================== */}
        {tab === 'goals' && (
          <div className="flex-1 overflow-y-auto p-6 space-y-8 bg-[#FAF9F6] dark:bg-[#0F1218]">
            {/* Active Goals Section */}
            <section className="space-y-3">
              <div className="flex items-center justify-between">
                <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                  Active on Canvas ({activeGoals.length})
                </h4>
                <span className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                  Close completed goals to clear the board while preserving every artifact &amp; thread
                </span>
              </div>

              {activeGoals.length === 0 ? (
                <div className="p-6 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] text-center space-y-1">
                  <p className="text-xs font-medium text-[#14171F] dark:text-[#F1F4F9]">
                    Canvas is clear—no active goals right now.
                  </p>
                  <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                    Ask the Orchestrator to launch a new goal, or reopen a closed goal below.
                  </p>
                </div>
              ) : (
                <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                  {activeGoals.map((goal) => {
                    const goalTasks = liveAgents.filter((a) => goal.spawnedTaskIds.includes(a.id));
                    const doneCount = goalTasks.filter((a) => a.status === 'done').length;
                    return (
                      <div
                        key={goal.id}
                        className="p-5 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] flex flex-col justify-between gap-4"
                      >
                        <div className="space-y-2">
                          <div className="flex items-center justify-between gap-2 text-xs">
                            <div className="flex items-center gap-1.5 min-w-0">
                              <ShortIdBadge tag={formatMentionTag('g', getShortId(goal, 'goal'))} />
                              <span className="font-mono text-[11px] text-[#2563EB] dark:text-[#60A5FA] truncate">
                                {goal.status === 'complete' ? 'Ready to close' : 'In progress'} · {goal.targetBranch}
                              </span>
                            </div>
                            <span className="font-mono-tabular text-[11px] text-[#5B6270] dark:text-[#94A0B8] shrink-0">
                              {doneCount}/{goalTasks.length} pods done
                            </span>
                          </div>
                          <h5 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                            {goal.title}
                          </h5>
                          <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                            {goal.prompt}
                          </p>
                          <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] pt-1">
                            Team: <span className="font-medium text-[#14171F] dark:text-[#F1F4F9]">{activeTeamName}</span>
                            {goalTasks.length > 0 && (
                              <span> · Pods: {goalTasks.map((t) => t.persona).join(', ')}</span>
                            )}
                          </div>
                        </div>

                        <div className="pt-3 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              onFocusNode(goal.id);
                              onClose();
                            }}
                            className="inline-flex items-center gap-1.5 text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                          >
                            <Crosshair className="w-3.5 h-3.5" />
                            Focus on Canvas
                          </button>

                          <button
                            type="button"
                            onClick={() => onCloseGoal(goal.id)}
                            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium hover:opacity-90 transition-opacity cursor-pointer"
                          >
                            <Archive className="w-3.5 h-3.5" />
                            Close &amp; Archive Goal
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>

            {/* Closed & Archived Goals Section */}
            <section className="space-y-3">
              <div className="flex items-center gap-2">
                <History className="w-4 h-4 text-[#5B6270] dark:text-[#94A0B8]" />
                <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                  Closed &amp; Archived Goals ({archivedGoals.length})
                </h4>
              </div>

              {archivedGoals.length === 0 ? (
                <div className="p-6 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] text-xs text-[#5B6270] dark:text-[#94A0B8] text-center">
                  No closed goals yet. Close any finished goal from the canvas or above to archive its snapshot here.
                </div>
              ) : (
                <div className="space-y-3">
                  {archivedGoals.map((arch) => (
                    <div
                      key={arch.id}
                      className="p-5 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] space-y-3.5"
                    >
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="space-y-1 min-w-0">
                          <div className="flex flex-wrap items-center gap-2 text-xs text-[#16A34A] dark:text-[#4ADE80]">
                            <CheckCircle2 className="w-3.5 h-3.5 shrink-0" />
                            <ShortIdBadge tag={formatMentionTag('g', getShortId(arch.goal, 'goal'))} />
                            <span className="font-medium">Closed {arch.closedAt}</span>
                            <span className="text-[#8D93A0]">·</span>
                            <span className="text-[#5B6270] dark:text-[#94A0B8]">{arch.teamName}</span>
                            <span className="text-[#8D93A0]">·</span>
                            <span className="font-mono text-[11px] text-[#8D93A0]">{arch.goal.targetBranch}</span>
                          </div>
                          <h5 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                            {arch.goal.title}
                          </h5>
                          <p className="text-xs text-[#5B6270] dark:text-[#94A0B8]">
                            {arch.goal.prompt}
                          </p>
                        </div>

                        <button
                          type="button"
                          onClick={() => {
                            onReopenGoal(arch.id);
                            onClose();
                          }}
                          className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] shrink-0 cursor-pointer"
                        >
                          <RotateCcw className="w-3.5 h-3.5" />
                          Reopen on Canvas
                        </button>
                      </div>

                      <div className="grid grid-cols-1 md:grid-cols-3 gap-3 pt-3 border-t border-[#ECEAE3] dark:border-[#232A38] text-xs">
                        <div className="space-y-1">
                          <div className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                            Tasks ({arch.tasks.length})
                          </div>
                          {arch.tasks.map((t) => (
                            <div key={t.id} className="text-[#14171F] dark:text-[#E2E8F0] truncate">
                              {t.persona} · {t.title}
                            </div>
                          ))}
                        </div>

                        <div className="space-y-1">
                          <div className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                            Outputs ({arch.outputs.length})
                          </div>
                          {arch.outputs.length === 0 ? (
                            <div className="text-[#8D93A0]">No output files</div>
                          ) : (
                            arch.outputs.map((o) => (
                              <button
                                key={o.id}
                                type="button"
                                onClick={() => {
                                  setSelectedOutputId(o.id);
                                  setOutputScope('all');
                                  setTab('outputs');
                                }}
                                className="flex items-center gap-1.5 text-left text-[#E05A47] hover:underline truncate cursor-pointer"
                              >
                                {getArtifactIcon(o.filePath)}
                                <span className="font-mono text-[11px] truncate">{o.filePath}</span>
                              </button>
                            ))
                          )}
                        </div>

                        <div className="space-y-1">
                          <div className="text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
                            Messages &amp; Events
                          </div>
                          <div className="text-[#14171F] dark:text-[#E2E8F0]">
                            {arch.messages.length} Orchestrator message{arch.messages.length === 1 ? '' : 's'} ·{' '}
                            {arch.activities.length} logged event{arch.activities.length === 1 ? '' : 's'}
                          </div>
                          <button
                            type="button"
                            onClick={() => {
                              setMsgGoalFilter(arch.goal.id);
                              setTab('messages');
                            }}
                            className="text-[11px] font-medium text-[#2563EB] dark:text-[#60A5FA] hover:underline cursor-pointer"
                          >
                            View goal thread →
                          </button>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>
          </div>
        )}

        {/* ==================== TAB 2: ORGANIZED OUTPUTS & ARTIFACTS ==================== */}
        {tab === 'outputs' && (
          <div className="flex-1 min-h-0 flex flex-col overflow-hidden">
            <div className="px-6 py-3 border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-center justify-between gap-3 shrink-0 bg-[#FAF9F6] dark:bg-[#10141D]">
              <div className="relative flex-1 min-w-[200px] max-w-xs">
                <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2" />
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Search briefs, scripts, files, authors..."
                  className="w-full text-xs pl-8 pr-2.5 py-1.5 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                />
              </div>

              <div className="flex flex-wrap items-center gap-4 text-xs">
                <div className="inline-flex rounded-lg p-0.5 bg-[#ECEAE3] dark:bg-[#1E2430]">
                  {(
                    [
                      { id: 'all', label: 'All' },
                      { id: 'live', label: 'Live Canvas' },
                      { id: 'archived', label: 'Closed Goals' },
                    ] as const
                  ).map((s) => (
                    <button
                      key={s.id}
                      type="button"
                      onClick={() => setOutputScope(s.id)}
                      className={`px-2.5 py-1 rounded-md text-xs font-medium cursor-pointer ${
                        outputScope === s.id
                          ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9] shadow-xs'
                          : 'text-[#5B6270] dark:text-[#94A0B8]'
                      }`}
                    >
                      {s.label}
                    </button>
                  ))}
                </div>

                <div className="flex items-center gap-1.5">
                  <span className="text-[#5B6270] dark:text-[#94A0B8]">Group by</span>
                  <div className="inline-flex rounded-lg p-0.5 bg-[#ECEAE3] dark:bg-[#1E2430]">
                    {(
                      [
                        { id: 'folder', label: 'Folder' },
                        { id: 'author', label: 'Member' },
                        { id: 'status', label: 'Status' },
                      ] as const
                    ).map((g) => (
                      <button
                        key={g.id}
                        type="button"
                        onClick={() => setGroupBy(g.id)}
                        className={`px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer ${
                          groupBy === g.id
                            ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9] shadow-xs'
                            : 'text-[#5B6270] dark:text-[#94A0B8]'
                        }`}
                      >
                        {g.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="flex items-center gap-1">
                  {(['all', 'pending', 'approved', 'changes_requested'] as const).map((st) => (
                    <button
                      key={st}
                      type="button"
                      onClick={() => setStatusFilter(st)}
                      className={`px-2 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer ${
                        statusFilter === st
                          ? 'bg-[#E05A47]/15 text-[#E05A47]'
                          : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                      }`}
                    >
                      {st === 'all'
                        ? 'All'
                        : st === 'pending'
                          ? 'Pending'
                          : st === 'approved'
                            ? 'Approved'
                            : 'Revising'}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            <div className="flex-1 min-h-0 flex overflow-hidden">
              {/* Left Tree */}
              <div className="w-[330px] border-r border-[#ECEAE3] dark:border-[#232A38] overflow-y-auto p-4 space-y-5 shrink-0">
                {groupedOutputs.length === 0 ? (
                  <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] text-center py-10">
                    No outputs match this filter.
                  </p>
                ) : (
                  groupedOutputs.map(([groupTitle, items]) => (
                    <div key={groupTitle} className="space-y-1.5">
                      <div className="flex items-center gap-1.5 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] px-1">
                        {groupBy === 'folder' ? (
                          <FolderOpen className="w-3.5 h-3.5 shrink-0" />
                        ) : groupBy === 'author' ? (
                          <User className="w-3.5 h-3.5 shrink-0" />
                        ) : null}
                        <span className="truncate font-mono">{groupTitle}</span>
                        <span className="ml-auto font-mono-tabular text-[#8D93A0]">
                          {items.length}
                        </span>
                      </div>

                      <div className="space-y-1">
                        {items.map((entry) => {
                          const item = entry.diff;
                          const isSelected = activeOutputItem?.diff.id === item.id;
                          const st = statusLabel(item.reviewStatus);
                          const fileName = item.filePath.split('/').pop() || item.filePath;
                          const dirPrefix = item.filePath.includes('/')
                            ? item.filePath.slice(0, item.filePath.lastIndexOf('/'))
                            : '';
                          return (
                            <button
                              key={item.id}
                              type="button"
                              onClick={() => {
                                setSelectedOutputId(item.id);
                                setShowRevisionInput(false);
                              }}
                              className={`w-full text-left px-3 py-2.5 rounded-xl border transition-colors cursor-pointer ${
                                isSelected
                                  ? 'bg-[#F7F6F3] dark:bg-[#1B212E] border-[#E05A47]/60'
                                  : 'bg-white dark:bg-[#141821] border-transparent hover:bg-[#FAF9F6] dark:hover:bg-[#181D27]'
                              }`}
                            >
                              <div className="flex items-center gap-2 min-w-0">
                                {getArtifactIcon(item.filePath)}
                                <span className="text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                                  {fileName}
                                </span>
                                {entry.archived && (
                                  <span className="ml-auto text-[10px] font-mono text-[#8D93A0] shrink-0">
                                    Archived
                                  </span>
                                )}
                              </div>
                              {dirPrefix && (
                                <div className="text-[11px] font-mono text-[#8D93A0] truncate pl-5.5 mt-0.5">
                                  {dirPrefix}/
                                </div>
                              )}
                              <div className="flex items-center justify-between gap-2 text-[11px] mt-1.5 pl-5.5">
                                <span className="text-[#5B6270] dark:text-[#94A0B8] truncate">
                                  {item.authorAgent}
                                </span>
                                <span className={`font-medium shrink-0 ${st.cls}`}>{st.text}</span>
                              </div>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  ))
                )}
              </div>

              {/* Right Preview Pane */}
              <div className="flex-1 min-w-0 flex flex-col overflow-hidden bg-[#FAF9F6] dark:bg-[#0F1218]">
                {!activeOutputItem ? (
                  <div className="flex-1 flex items-center justify-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
                    Select an output from the left to read, review, or download.
                  </div>
                ) : (
                  <>
                    <div className="px-6 py-4 bg-white dark:bg-[#141821] border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-start justify-between gap-4">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          {getArtifactIcon(activeOutputItem.diff.filePath)}
                          <h4 className="font-mono text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                            {activeOutputItem.diff.filePath}
                          </h4>
                          <ShortIdBadge tag={formatMentionTag('o', getShortId(activeOutputItem.diff, 'diff'))} />
                          {activeOutputItem.archived && (
                            <span className="text-[11px] text-[#8D93A0] font-medium">
                              · From closed goal
                            </span>
                          )}
                        </div>
                        <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-1">
                          {activeOutputItem.diff.summary}
                        </p>
                        <div className="flex flex-wrap items-center gap-2 text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-2 font-mono">
                          <span>Author: {activeOutputItem.diff.authorAgent}</span>
                          <span>·</span>
                          <span className="inline-flex items-center gap-1">
                            <Laptop className="w-3 h-3" />
                            {activeOutputItem.diff.deviceName || 'Hub'}
                          </span>
                          {activeOutputItem.diff.workingDir && (
                            <>
                              <span>·</span>
                              <span>{activeOutputItem.diff.workingDir}</span>
                            </>
                          )}
                        </div>
                      </div>

                      <div className="flex items-center gap-2 shrink-0">
                        <div className="inline-flex rounded-lg p-0.5 bg-[#ECEAE3] dark:bg-[#1E2430]">
                          <button
                            type="button"
                            onClick={() => setPreviewMode('clean')}
                            className={`px-2.5 py-1 rounded-md text-xs font-medium cursor-pointer ${
                              previewMode === 'clean'
                                ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9]'
                                : 'text-[#5B6270] dark:text-[#94A0B8]'
                            }`}
                          >
                            Clean Output
                          </button>
                          <button
                            type="button"
                            onClick={() => setPreviewMode('redline')}
                            className={`px-2.5 py-1 rounded-md text-xs font-medium cursor-pointer ${
                              previewMode === 'redline'
                                ? 'bg-white dark:bg-[#141821] text-[#14171F] dark:text-[#F1F4F9]'
                                : 'text-[#5B6270] dark:text-[#94A0B8]'
                            }`}
                          >
                            Tracked Redline
                          </button>
                        </div>

                        <button
                          type="button"
                          onClick={() => handleDownload(activeOutputItem.diff)}
                          className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
                        >
                          <Download className="w-3.5 h-3.5" />
                          Download
                        </button>
                      </div>
                    </div>

                    <div className="flex-1 overflow-y-auto p-6">
                      <div className="rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] overflow-hidden">
                        {previewMode === 'clean' ? (
                          <div className="p-5">
                            <OutputPreview
                              output={activeOutputItem.diff}
                              siblings={
                                activeOutputItem.archived
                                  ? archivedGoals.find((a) => a.outputs.includes(activeOutputItem.diff))?.outputs
                                  : board.nodes
                              }
                            />
                          </div>
                        ) : (
                          <div className="font-mono text-xs divide-y divide-[#F2F0EB] dark:divide-[#1E2430]">
                            {activeOutputItem.diff.lines.map((line) => (
                              <div
                                key={line.id}
                                className={`px-4 py-1.5 flex items-start gap-3 ${
                                  line.type === 'add'
                                    ? 'bg-[#16A34A]/10 text-[#15803D] dark:text-[#86EFAC]'
                                    : line.type === 'remove'
                                      ? 'bg-[#DC2626]/10 text-[#B91C1C] dark:text-[#FCA5A5] line-through'
                                      : 'text-[#374151] dark:text-[#CBD5E1]'
                                }`}
                              >
                                <span className="w-7 text-right text-[#8D93A0] select-none shrink-0 font-mono-tabular">
                                  {line.lineNumber}
                                </span>
                                <span className="w-3 shrink-0 select-none">
                                  {line.type === 'add' ? '+' : line.type === 'remove' ? '-' : ' '}
                                </span>
                                <span className="whitespace-pre-wrap break-words flex-1">
                                  {line.content || ' '}
                                </span>
                              </div>
                            ))}
                          </div>
                        )}
                      </div>

                      {showRevisionInput && !activeOutputItem.archived && (
                        <form
                          onSubmit={(e) => {
                            e.preventDefault();
                            onRequestChanges(activeOutputItem.diff.id, revisionNote);
                            setRevisionNote('');
                            setShowRevisionInput(false);
                          }}
                          className="mt-4 p-3 rounded-xl bg-white dark:bg-[#141821] border border-[#D97706]/50 space-y-2"
                        >
                          <label className="block text-xs font-medium text-[#14171F] dark:text-[#F1F4F9]">
                            Revision instructions for {activeOutputItem.diff.authorAgent}
                          </label>
                          <input
                            autoFocus
                            value={revisionNote}
                            onChange={(e) => setRevisionNote(e.target.value)}
                            placeholder="e.g. Add counter-example or tighten opening paragraph..."
                            className="w-full text-xs px-3 py-2 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] outline-none focus:border-[#E05A47]"
                          />
                          <div className="flex justify-end gap-2">
                            <button
                              type="button"
                              onClick={() => setShowRevisionInput(false)}
                              className="px-2.5 py-1 rounded-md text-xs text-[#5B6270] cursor-pointer"
                            >
                              Cancel
                            </button>
                            <button
                              type="submit"
                              className="px-3 py-1 rounded-md bg-[#D97706] text-white text-xs font-medium cursor-pointer"
                            >
                              Send to Orchestrator
                            </button>
                          </div>
                        </form>
                      )}
                    </div>

                    {!activeOutputItem.archived && (
                      <div className="px-6 py-3 bg-white dark:bg-[#141821] border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-3">
                        <div className="flex items-center gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              onFocusNode(activeOutputItem.diff.id);
                              onClose();
                            }}
                            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
                          >
                            <Crosshair className="w-3.5 h-3.5" />
                            Locate on Board
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              onClose();
                              onInspectDiff(activeOutputItem.diff.id);
                            }}
                            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                          >
                            <Maximize2 className="w-3.5 h-3.5" />
                            Line-by-Line Review
                          </button>
                        </div>

                        <div className="flex items-center gap-2">
                          <button
                            type="button"
                            onClick={() => setShowRevisionInput((v) => !v)}
                            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[#D97706]/50 text-[#D97706] dark:text-[#FBBF24] hover:bg-[#D97706]/10 text-xs font-medium cursor-pointer"
                          >
                            <RotateCcw className="w-3.5 h-3.5" />
                            Request Changes
                          </button>
                          {activeOutputItem.diff.reviewStatus !== 'approved' && (
                            <button
                              type="button"
                              onClick={() => onApproveDiff(activeOutputItem.diff.id)}
                              className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-[#16A34A] hover:bg-[#15803D] text-white text-xs font-medium cursor-pointer"
                            >
                              <Check className="w-3.5 h-3.5" />
                              Approve Output
                            </button>
                          )}
                        </div>
                      </div>
                    )}
                  </>
                )}
              </div>
            </div>
          </div>
        )}

        {/* ==================== TAB 3: ALL TASKS (ACTIVE + CLOSED) ==================== */}
        {tab === 'tasks' && (
          <div className="flex-1 min-h-0 flex flex-col overflow-hidden bg-[#FAF9F6] dark:bg-[#0F1218]">
            <div className="px-6 py-3 border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-center justify-between gap-3 bg-white dark:bg-[#141821]">
              <div className="relative flex-1 min-w-[200px] max-w-xs">
                <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2" />
                <input
                  value={taskQuery}
                  onChange={(e) => setTaskQuery(e.target.value)}
                  placeholder="Search tasks, members, roles, CLIs..."
                  className="w-full text-xs pl-8 pr-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                />
              </div>

              <div className="flex items-center gap-1 text-xs">
                {(
                  [
                    { id: 'all', label: 'All' },
                    { id: 'active', label: 'Running / Revising' },
                    { id: 'blocked', label: 'Needs You' },
                    { id: 'done', label: 'Completed' },
                  ] as const
                ).map((f) => (
                  <button
                    key={f.id}
                    type="button"
                    onClick={() => setTaskStatusFilter(f.id)}
                    className={`px-2.5 py-1 rounded-md font-medium cursor-pointer ${
                      taskStatusFilter === f.id
                        ? 'bg-[#E05A47]/15 text-[#E05A47]'
                        : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                    }`}
                  >
                    {f.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-6">
              <div className="rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] divide-y divide-[#ECEAE3] dark:divide-[#232A38]">
                {filteredTasks.length === 0 ? (
                  <div className="p-10 text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
                    No tasks match this filter.
                  </div>
                ) : (
                  filteredTasks.map(({ agent, archived, goalTitle }) => {
                    const meta = agentStatusMeta(agent.status);
                    const doneSteps = agent.steps.filter((s) => s.done).length;
                    return (
                      <div
                        key={agent.id}
                        className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-4 hover:bg-[#FAF9F6] dark:hover:bg-[#181D27] transition-colors"
                      >
                        <div className="flex items-start gap-3 min-w-0 flex-1">
                          <span
                            style={{ backgroundColor: agent.accentHex }}
                            className="w-8 h-8 rounded-lg text-[11px] font-mono-tabular font-semibold text-white inline-flex items-center justify-center shrink-0 mt-0.5"
                          >
                            {agent.monogram}
                          </span>
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                                {agent.title}
                              </span>
                              <ShortIdBadge tag={formatMentionTag('t', getShortId(agent, 'agent'))} />
                              <span className={`text-[11px] font-medium ${meta.text}`}>
                                · {meta.label}
                              </span>
                              {archived && (
                                <span className="text-[11px] font-mono text-[#8D93A0]">
                                  · Closed goal
                                </span>
                              )}
                            </div>
                            <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] mt-0.5">
                              {agent.persona} ({agent.roleLabel || 'Member'}) · {agent.cliRuntime || 'Agent'}{' '}
                              @ {(agent.effortLevel || 'medium').toUpperCase()} effort ·{' '}
                              {agent.deviceName || 'Hub'} ({agent.workingDir || '~/workspace'})
                            </div>
                            {goalTitle && (
                              <div className="text-[11px] text-[#8D93A0] mt-0.5 truncate">
                                Goal: {goalTitle}
                              </div>
                            )}
                          </div>
                        </div>

                        <div className="flex items-center gap-4 shrink-0 text-xs">
                          <div className="text-right font-mono-tabular">
                            <div className="text-[#14171F] dark:text-[#F1F4F9] font-medium">
                              {doneSteps}/{agent.steps.length} steps
                            </div>
                            <div className="text-[11px] text-[#8D93A0]">
                              {formatDuration(agent.elapsedSeconds)}
                            </div>
                          </div>

                          {!archived && (
                            <div className="flex items-center gap-1.5">
                              <button
                                type="button"
                                onClick={() => {
                                  onFocusNode(agent.id);
                                  onClose();
                                }}
                                className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] cursor-pointer"
                              >
                                <Crosshair className="w-3 h-3" />
                                Focus
                              </button>
                              <button
                                type="button"
                                onClick={() => {
                                  onClose();
                                  onInspectAgent(agent.id);
                                }}
                                className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] text-xs font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                              >
                                <Terminal className="w-3 h-3" />
                                Session
                              </button>
                            </div>
                          )}
                        </div>
                      </div>
                    );
                  })
                )}
              </div>
            </div>
          </div>
        )}

        {/* ==================== TAB 4: AGENT ACTIVITY TIMELINE ==================== */}
        {tab === 'timeline' && (
          <div className="flex-1 overflow-y-auto p-6 space-y-6 bg-[#FAF9F6] dark:bg-[#0F1218]">
            {/* Summary Metrics Strip */}
            <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
              <div className="p-4 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040]">
                <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">Agent Swimlanes</div>
                <div className="font-display text-xl font-semibold text-[#14171F] dark:text-[#F1F4F9] font-mono-tabular mt-1">
                  {timelineData.lanes.length}
                </div>
              </div>
              <div className="p-4 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040]">
                <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">Total Agent Runtime</div>
                <div className="font-display text-xl font-semibold text-[#14171F] dark:text-[#F1F4F9] font-mono-tabular mt-1">
                  {formatDuration(timelineData.totalComputeSec)}
                </div>
              </div>
              <div className="p-4 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040]">
                <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">Steps Verified</div>
                <div className="font-display text-xl font-semibold text-[#16A34A] dark:text-[#4ADE80] font-mono-tabular mt-1">
                  {timelineData.completedSteps}/{timelineData.totalStepsAll}
                </div>
              </div>
              <div className="p-4 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040]">
                <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">Bottleneck Gates</div>
                <div
                  className={`font-display text-xl font-semibold font-mono-tabular mt-1 ${
                    timelineData.blockedCount > 0
                      ? 'text-[#DC2626] dark:text-[#F87171]'
                      : 'text-[#14171F] dark:text-[#F1F4F9]'
                  }`}
                >
                  {timelineData.blockedCount}
                </div>
              </div>
            </div>

            {/* Visual Horizontal Agent Activity Swimlanes (Gantt) */}
            <div className="rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] overflow-hidden">
              <div className="px-5 py-3.5 border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-2">
                  <Clock className="w-4 h-4 text-[#E05A47]" />
                  <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                    Agent Execution Swimlanes
                  </h4>
                </div>

                <div className="flex items-center gap-4 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                  <span className="inline-flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-xs bg-[#2563EB]" /> Running
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-xs bg-[#F97316]" /> Revising
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-xs bg-[#EF4444]" /> Gate Blocked
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-xs bg-[#16A34A]" /> Complete
                  </span>
                </div>
              </div>

              {/* Axis Header */}
              <div className="px-5 py-2 border-b border-[#F2F0EB] dark:border-[#1E2430] flex items-center text-[10px] font-mono-tabular text-[#8D93A0]">
                <div className="w-[230px] shrink-0">MEMBER · CLI · EFFORT</div>
                <div className="flex-1 flex items-center justify-between">
                  <span>0s</span>
                  <span>{formatDuration(Math.round(timelineData.maxSec * 0.25))}</span>
                  <span>{formatDuration(Math.round(timelineData.maxSec * 0.5))}</span>
                  <span>{formatDuration(Math.round(timelineData.maxSec * 0.75))}</span>
                  <span>{formatDuration(Math.round(timelineData.maxSec))}</span>
                </div>
              </div>

              <div className="divide-y divide-[#F2F0EB] dark:divide-[#1E2430]">
                {timelineData.lanes.map((lane) => {
                  const meta = agentStatusMeta(lane.agent.status);
                  const stepPct = Math.round((lane.doneSteps / lane.totalSteps) * 100);
                  return (
                    <div
                      key={lane.agent.id}
                      onClick={() => {
                        if (!lane.archived) {
                          onFocusNode(lane.agent.id);
                          onClose();
                        }
                      }}
                      className={`px-5 py-3 flex items-center gap-4 ${
                        lane.archived
                          ? 'opacity-75'
                          : 'hover:bg-[#FAF9F6] dark:hover:bg-[#181D27] cursor-pointer'
                      }`}
                    >
                      <div className="w-[230px] shrink-0 flex items-center gap-2.5 min-w-0">
                        <span
                          style={{ backgroundColor: lane.agent.accentHex }}
                          className="w-6 h-6 rounded-md text-[10px] font-mono-tabular font-semibold text-white inline-flex items-center justify-center shrink-0"
                        >
                          {lane.agent.monogram}
                        </span>
                        <div className="min-w-0">
                          <div className="text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                            {lane.agent.persona}{' '}
                            {lane.archived && (
                              <span className="font-normal text-[10px] text-[#8D93A0]">(Closed)</span>
                            )}
                          </div>
                          <div className="text-[10px] font-mono text-[#5B6270] dark:text-[#94A0B8] truncate">
                            {lane.agent.cliRuntime || 'Agent'} · {(lane.agent.effortLevel || 'med').toUpperCase()}
                          </div>
                        </div>
                      </div>

                      <div className="flex-1 relative h-8 rounded-lg bg-[#F5F4F0] dark:bg-[#0F1218] overflow-hidden">
                        {/* Vertical guide lines */}
                        <div className="absolute inset-0 flex justify-between pointer-events-none px-0">
                          {[0, 1, 2, 3, 4].map((i) => (
                            <div key={i} className="w-px h-full bg-[#E5E2D9]/60 dark:bg-[#232A38]/60" />
                          ))}
                        </div>

                        {/* Execution bar */}
                        <div
                          style={{
                            left: `${lane.startPct}%`,
                            width: `${Math.min(100 - lane.startPct, lane.widthPct)}%`,
                            backgroundColor: meta.bar,
                          }}
                          className="absolute top-1 bottom-1 rounded-md px-2 flex items-center justify-between text-[11px] text-white font-medium shadow-xs overflow-hidden"
                        >
                          <span className="truncate">{lane.agent.title}</span>
                          <span className="font-mono-tabular text-[10px] opacity-90 ml-2 shrink-0">
                            {stepPct}% · {formatDuration(lane.agent.elapsedSeconds)}
                          </span>
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>

            {/* Chronological Activity Stream */}
            <div className="rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] overflow-hidden">
              <div className="px-5 py-3 border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-center justify-between gap-2">
                <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                  Chronological Activity Stream ({filteredActivities.length})
                </h4>
                <div className="flex items-center gap-1 text-xs">
                  {(['all', 'steer', 'gate', 'handoff', 'diff', 'system'] as const).map((k) => (
                    <button
                      key={k}
                      type="button"
                      onClick={() => setActivityKindFilter(k)}
                      className={`px-2 py-1 rounded-md capitalize cursor-pointer ${
                        activityKindFilter === k
                          ? 'bg-[#E05A47]/15 text-[#E05A47] font-medium'
                          : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                      }`}
                    >
                      {k}
                    </button>
                  ))}
                </div>
              </div>

              <div className="divide-y divide-[#F2F0EB] dark:divide-[#1E2430] max-h-[300px] overflow-y-auto">
                {filteredActivities.map((act) => (
                  <div
                    key={act.id}
                    onClick={() => {
                      if (act.nodeId && board.nodes.some((n) => n.id === act.nodeId)) {
                        onFocusNode(act.nodeId);
                        onClose();
                      }
                    }}
                    className="px-5 py-3 flex items-start justify-between gap-4 hover:bg-[#FAF9F6] dark:hover:bg-[#181D27] cursor-pointer"
                  >
                    <div className="min-w-0">
                      <div className="text-xs text-[#14171F] dark:text-[#F1F4F9]">
                        <span className="font-semibold">{act.actor}</span>{' '}
                        <span className="text-[#5B6270] dark:text-[#94A0B8]">{act.action}</span>
                      </div>
                      <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] mt-0.5">{act.detail}</p>
                    </div>
                    <span className="text-[11px] font-mono-tabular text-[#8D93A0] whitespace-nowrap shrink-0">
                      {act.timestamp}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}

        {/* ==================== TAB 5: MESSAGES & THREADS ARCHIVE ==================== */}
        {tab === 'messages' && (
          <div className="flex-1 min-h-0 flex flex-col overflow-hidden bg-[#FAF9F6] dark:bg-[#0F1218]">
            <div className="px-6 py-3 border-b border-[#ECEAE3] dark:border-[#232A38] flex flex-wrap items-center justify-between gap-3 bg-white dark:bg-[#141821]">
              <div className="relative flex-1 min-w-[200px] max-w-xs">
                <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2" />
                <input
                  value={msgQuery}
                  onChange={(e) => setMsgQuery(e.target.value)}
                  placeholder="Search messages, questions, replies..."
                  className="w-full text-xs pl-8 pr-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                />
              </div>

              <div className="flex flex-wrap items-center gap-3 text-xs">
                <select
                  value={msgGoalFilter}
                  onChange={(e) => setMsgGoalFilter(e.target.value)}
                  className="text-xs px-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none"
                >
                  <option value="all">All Goals</option>
                  {goalOptions.map((g) => (
                    <option key={g.id} value={g.id}>
                      {g.closed ? `[Closed] ${g.title}` : g.title}
                    </option>
                  ))}
                </select>

                <div className="flex items-center gap-1">
                  {(
                    [
                      { id: 'all', label: 'All' },
                      { id: 'inquiry', label: 'Threaded Q&A' },
                      { id: 'standalone', label: 'Standalone' },
                    ] as const
                  ).map((s) => (
                    <button
                      key={s.id}
                      type="button"
                      onClick={() => setMsgScope(s.id)}
                      className={`px-2.5 py-1 rounded-md font-medium cursor-pointer ${
                        msgScope === s.id
                          ? 'bg-[#E05A47]/15 text-[#E05A47]'
                          : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                      }`}
                    >
                      {s.label}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-3">
              {threadedMessages.length === 0 ? (
                <div className="p-10 text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
                  No messages match this filter.
                </div>
              ) : (
                threadedMessages.map(({ msg, replies }) => (
                  <div
                    key={msg.id}
                    className="p-4 rounded-xl bg-white dark:bg-[#141821] border border-[#E5E2D9] dark:border-[#283040] space-y-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <div className="flex items-center gap-1.5">
                        <span className="font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                          {msg.sender === 'operator' ? 'Operator' : 'Orchestrator'}
                        </span>
                        {msg.intentTag && (
                          <>
                            <span className="text-[#8D93A0]">·</span>
                            <span className="text-[#E05A47] font-medium">{msg.intentTag}</span>
                          </>
                        )}
                        {msg.goalTitle && (
                          <>
                            <span className="text-[#8D93A0]">·</span>
                            <span className="text-[#2563EB] dark:text-[#60A5FA]">{msg.goalTitle}</span>
                          </>
                        )}
                      </div>
                      <span className="text-[11px] font-mono-tabular text-[#8D93A0]">{msg.timestamp}</span>
                    </div>

                    <p className="text-xs leading-relaxed text-[#1E2430] dark:text-[#DCE3F0] whitespace-pre-wrap">
                      {msg.text}
                    </p>

                    {replies.length > 0 && (
                      <div className="pl-4 border-l-2 border-[#E5E2D9] dark:border-[#283040] space-y-2.5 pt-1">
                        {replies.map((r) => (
                          <div key={r.id} className="space-y-1">
                            <div className="flex items-center gap-1.5 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                              <CornerDownRight className="w-3 h-3 text-[#E05A47]" />
                              <span className="font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                                {r.sender === 'operator' ? 'Operator' : 'Orchestrator'}
                              </span>
                              <span>·</span>
                              <span>{r.timestamp}</span>
                            </div>
                            <p className="text-xs leading-relaxed text-[#374151] dark:text-[#CBD5E1] whitespace-pre-wrap pl-4">
                              {r.text}
                            </p>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
