import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  ArrowUpRight,
  BookOpen,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  CornerDownRight,
  Crosshair,
  FileCode2,
  FolderGit2,
  HelpCircle,
  Inbox,
  Loader2,
  MessageSquareText,
  Reply,
  Search,
  Send,
  ShieldAlert,
  Sparkles,
  Terminal,
  UserPlus,
  X,
} from 'lucide-react';
import { computeContextAwareSuggestions } from '../engine/simulator';
import {
  ActivityItem,
  AgentTeam,
  Board,
  ChatMessage,
  ClientDevice,
  InboxItem,
  MemoryEntry,
  PersonaProfile,
  Skill,
} from '../types/board';

export type DrawerTab = 'orchestrator' | 'inbox' | 'feed';

export interface DrawerGoalOption {
  id: string;
  title: string;
  closed?: boolean;
}

interface WorkspaceDrawerProps {
  open: boolean;
  activeTab: DrawerTab;
  board: Board;
  activeTeam: AgentTeam | undefined;
  personas: PersonaProfile[];
  skills: Skill[];
  devices: ClientDevice[];
  simMode?: boolean;
  mountedRepoLabels: string[];
  goals: DrawerGoalOption[];
  chatMessages: ChatMessage[];
  chatSeedText: string;
  orchestratorThinking: boolean;
  inboxItems: InboxItem[];
  activities: ActivityItem[];
  onTabChange: (tab: DrawerTab) => void;
  onClose: () => void;
  onClearChatSeed: () => void;
  onSendOrchestrator: (
    text: string,
    options?: { replyToMessageId?: string; goalId?: string }
  ) => void;
  onOpenStudioTab: (tab: 'teams' | 'library' | 'devices') => void;
  onFocusNode: (nodeId: string) => void;
  onInspectDiff: (diffId: string) => void;
  onResolveInbox: (
    itemId: string,
    resolution: string,
    actionType: 'approve' | 'deny' | 'answer',
    pinToMemory?: boolean
  ) => void;
  onPinMemory: (text: string, category: MemoryEntry['category']) => void;
}

type ChatFilterMode = 'all' | 'threads' | 'standalone';

export const WorkspaceDrawer: React.FC<WorkspaceDrawerProps> = ({
  open,
  activeTab,
  board,
  activeTeam,
  personas,
  skills,
  devices,
  simMode,
  mountedRepoLabels,
  goals,
  chatMessages,
  chatSeedText,
  orchestratorThinking,
  inboxItems,
  activities,
  onTabChange,
  onClose,
  onClearChatSeed,
  onSendOrchestrator,
  onOpenStudioTab,
  onFocusNode,
  onInspectDiff,
  onResolveInbox,
  onPinMemory,
}) => {
  const [chatInput, setChatInput] = useState('');
  const [chatFilter, setChatFilter] = useState<ChatFilterMode>('all');
  const [goalFilterId, setGoalFilterId] = useState<string>('all');
  const [collapsedThreads, setCollapsedThreads] = useState<Record<string, boolean>>({});
  const [replyingToId, setReplyingToId] = useState<string | null>(null);
  const [threadDraft, setThreadDraft] = useState('');

  const [inboxFilter, setInboxFilter] = useState<'open' | 'resolved'>('open');
  const [customReplies, setCustomReplies] = useState<Record<string, string>>({});
  const [pinFlags, setPinFlags] = useState<Record<string, boolean>>({});
  const [feedQuery, setFeedQuery] = useState('');
  const [quickMemory, setQuickMemory] = useState('');
  const chatEndRef = useRef<HTMLDivElement>(null);
  const chatInputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (chatSeedText) {
      setChatInput(chatSeedText);
      onClearChatSeed();
      window.setTimeout(() => chatInputRef.current?.focus(), 40);
    }
  }, [chatSeedText, onClearChatSeed]);

  useEffect(() => {
    if (activeTab === 'orchestrator' && !replyingToId) {
      chatEndRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [chatMessages.length, orchestratorThinking, activeTab, replyingToId]);

  // Group top-level messages + nested replies (threaded non-mutating Q&A and thread replies)
  const threadedGroups = useMemo(() => {
    const repliesByParent = new Map<string, ChatMessage[]>();
    const topLevel: ChatMessage[] = [];

    for (const msg of chatMessages) {
      if (msg.parentMessageId) {
        const list = repliesByParent.get(msg.parentMessageId) ?? [];
        list.push(msg);
        repliesByParent.set(msg.parentMessageId, list);
      } else {
        topLevel.push(msg);
      }
    }

    return topLevel
      .map((msg) => ({ msg, replies: repliesByParent.get(msg.id) ?? [] }))
      .filter(({ msg, replies }) => {
        const cat =
          msg.category ??
          (msg.intentTag === 'Inquiry'
            ? 'inquiry'
            : msg.goalId
              ? 'goal'
              : 'standalone');

        if (goalFilterId !== 'all' && msg.goalId !== goalFilterId) return false;
        if (chatFilter === 'threads') {
          return cat === 'inquiry' || replies.length > 0;
        }
        if (chatFilter === 'standalone') {
          return cat === 'standalone' || cat === 'workspace' || !msg.goalId;
        }
        return true;
      });
  }, [chatMessages, chatFilter, goalFilterId]);

  const contextSuggestions = useMemo(
    () => computeContextAwareSuggestions(board, activeTeam, personas, skills, devices, Boolean(simMode)),
    [board, activeTeam, personas, skills, devices, simMode]
  );

  if (!open) return null;

  const openItems = inboxItems.filter((i) => i.status === 'open');
  const resolvedItems = inboxItems.filter((i) => i.status === 'resolved');
  const visibleInbox = inboxFilter === 'open' ? openItems : resolvedItems;

  const filteredFeed = activities.filter((a) => {
    if (!feedQuery.trim()) return true;
    const q = feedQuery.toLowerCase();
    return (
      a.actor.toLowerCase().includes(q) ||
      a.action.toLowerCase().includes(q) ||
      a.detail.toLowerCase().includes(q)
    );
  });

  const handleChatSubmit = (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!chatInput.trim() || orchestratorThinking) return;
    onSendOrchestrator(chatInput.trim(), {
      goalId: goalFilterId !== 'all' ? goalFilterId : undefined,
    });
    setChatInput('');
  };

  const handleThreadSubmit = (parentMsg: ChatMessage) => {
    if (!threadDraft.trim() || orchestratorThinking) return;
    onSendOrchestrator(threadDraft.trim(), {
      replyToMessageId: parentMsg.id,
      goalId: parentMsg.goalId,
    });
    setThreadDraft('');
    setReplyingToId(null);
    setCollapsedThreads((prev) => ({ ...prev, [parentMsg.id]: false }));
  };

  const handleQuickMemorySubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!quickMemory.trim()) return;
    onPinMemory(quickMemory, 'Decision');
    setQuickMemory('');
  };

  return (
    <aside className="w-[404px] max-w-[92vw] h-full bg-white dark:bg-[#141821] border-l border-[#E5E2D9] dark:border-[#242B3A] flex flex-col z-30 shrink-0 shadow-[-4px_0_24px_rgba(15,18,24,0.05)] dark:shadow-[-4px_0_24px_rgba(0,0,0,0.3)]">
      {/* Drawer Header with 3 Segmented Tabs */}
      <div className="p-3 border-b border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2">
        <div className="flex-1 flex items-center gap-1 p-1 rounded-lg bg-[#F2F0EB] dark:bg-[#0F1218]">
          <button
            type="button"
            onClick={() => onTabChange('orchestrator')}
            className={`flex-1 inline-flex items-center justify-center gap-1 px-2 py-1.5 rounded-md text-xs font-medium transition-colors whitespace-nowrap cursor-pointer ${
              activeTab === 'orchestrator'
                ? 'bg-white dark:bg-[#1E2430] text-[#14171F] dark:text-[#F1F4F9] shadow-sm'
                : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
            }`}
          >
            <MessageSquareText className="w-3.5 h-3.5" />
            Orchestrator
          </button>
          <button
            type="button"
            onClick={() => onTabChange('inbox')}
            className={`flex-1 inline-flex items-center justify-center gap-1 px-2 py-1.5 rounded-md text-xs font-medium transition-colors whitespace-nowrap cursor-pointer ${
              activeTab === 'inbox'
                ? 'bg-white dark:bg-[#1E2430] text-[#14171F] dark:text-[#F1F4F9] shadow-sm'
                : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
            }`}
          >
            <Inbox className="w-3.5 h-3.5" />
            Inbox
            <span
              className={`font-mono-tabular ${
                openItems.length > 0 ? 'text-[#D97706] dark:text-[#FBBF24] font-semibold' : 'opacity-70'
              }`}
            >
              ({openItems.length})
            </span>
          </button>
          <button
            type="button"
            onClick={() => onTabChange('feed')}
            className={`flex-1 inline-flex items-center justify-center gap-1 px-2 py-1.5 rounded-md text-xs font-medium transition-colors whitespace-nowrap cursor-pointer ${
              activeTab === 'feed'
                ? 'bg-white dark:bg-[#1E2430] text-[#14171F] dark:text-[#F1F4F9] shadow-sm'
                : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
            }`}
          >
            <Activity className="w-3.5 h-3.5" />
            Feed
          </button>
        </div>

        <button
          type="button"
          onClick={onClose}
          aria-label="Close drawer"
          className="p-1.5 rounded-lg text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#1E2430] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
        >
          <X className="w-4 h-4" />
        </button>
      </div>

      {/* TAB 1: ORCHESTRATOR CHAT (Threaded Non-Mutating Q&A + Goal/Message Filters) */}
      {activeTab === 'orchestrator' && (
        <div className="flex-1 flex flex-col min-h-0">
          {/* Active Squad + Mounted Folders Context */}
          <div className="px-4 py-2 border-b border-[#F0EEE8] dark:border-[#1E2430] bg-[#FAF9F7] dark:bg-[#10141C] flex items-center justify-between gap-2 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
            <div className="flex items-center gap-1.5 min-w-0 truncate">
              <FolderGit2 className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />
              <span className="font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
                {activeTeam?.name ?? 'No team yet'}
              </span>
              <span aria-hidden="true">·</span>
              <span className="truncate">
                {mountedRepoLabels.length > 0
                  ? mountedRepoLabels.join(', ')
                  : 'No folders mounted'}
              </span>
            </div>
            <button
              type="button"
              onClick={() => onOpenStudioTab('teams')}
              className="font-medium text-[#E05A47] hover:underline whitespace-nowrap shrink-0 cursor-pointer"
            >
              Studio
            </button>
          </div>

          {/* Message Filter Bar (All / Threads / Standalone + Goal Scope Selector) */}
          <div className="px-3.5 py-2 border-b border-[#F0EEE8] dark:border-[#1E2430] flex items-center justify-between gap-2 text-[11px]">
            <div className="flex items-center gap-1 shrink-0">
              {(
                [
                  { id: 'all', label: 'All' },
                  { id: 'threads', label: 'Threads' },
                  { id: 'standalone', label: 'Indie' },
                ] as const
              ).map((f) => (
                <button
                  key={f.id}
                  type="button"
                  onClick={() => setChatFilter(f.id)}
                  className={`px-2 py-1 rounded-md font-medium transition-colors cursor-pointer ${
                    chatFilter === f.id
                      ? 'bg-[#E05A47]/15 text-[#E05A47]'
                      : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                  }`}
                >
                  {f.label}
                </button>
              ))}
            </div>

            <select
              aria-label="Filter messages by goal"
              value={goalFilterId}
              onChange={(e) => setGoalFilterId(e.target.value)}
              className="max-w-[170px] truncate text-[11px] px-2 py-1 rounded-md bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none"
            >
              <option value="all">All Goals</option>
              {goals.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.closed ? `[Closed] ${g.title}` : g.title}
                </option>
              ))}
            </select>
          </div>

          {/* Chat Transcript with Nested Threads */}
          <div className="flex-1 overflow-y-auto p-4 space-y-4">
            {threadedGroups.length === 0 ? (
              <div className="py-10 text-center text-xs text-[#5B6270] dark:text-[#94A0B8] space-y-1.5">
                {chatMessages.length === 0 ? (
                  <>
                    <div className="font-medium text-[#14171F] dark:text-[#F1F4F9]">
                      Fresh workspace
                    </div>
                    <p>
                      Pair a device via <code className="font-mono">teefd</code>, create a team in Studio, or send a message below.
                    </p>
                  </>
                ) : (
                  <p>No messages match this filter. Ask a question to start a thread or switch filters above.</p>
                )}
              </div>
            ) : (
              threadedGroups.map(({ msg, replies }) => {
                const isOperator = msg.sender === 'operator';
                const isCollapsed = collapsedThreads[msg.id] ?? false;
                const isReplyingHere = replyingToId === msg.id;

                return (
                  <div key={msg.id} className="space-y-2">
                    <div className={`flex flex-col ${isOperator ? 'items-end' : 'items-start'}`}>
                      <div className="flex items-center gap-1.5 text-[11px] text-[#5B6270] dark:text-[#94A0B8] mb-1 max-w-full">
                        <span className="font-medium text-[#14171F] dark:text-[#F1F4F9]">
                          {isOperator ? 'Operator' : 'Orchestrator'}
                        </span>
                        {msg.intentTag && (
                          <>
                            <span aria-hidden="true">·</span>
                            <span className="text-[#E05A47]">{msg.intentTag}</span>
                          </>
                        )}
                        {msg.goalTitle && (
                          <>
                            <span aria-hidden="true">·</span>
                            <span className="text-[#2563EB] dark:text-[#60A5FA] truncate max-w-[130px]">
                              {msg.goalTitle}
                            </span>
                          </>
                        )}
                        <span aria-hidden="true">·</span>
                        <span className="shrink-0">{msg.timestamp}</span>
                      </div>

                      <div
                        className={`max-w-[94%] rounded-xl px-3.5 py-2.5 text-xs leading-relaxed ${
                          isOperator
                            ? 'bg-[#14171F] text-white dark:bg-[#F1F4F9] dark:text-[#0F1218]'
                            : 'bg-[#F7F6F3] dark:bg-[#1B202C] text-[#1E2430] dark:text-[#DCE3F0] border border-[#E5E2D9] dark:border-[#283040]'
                        }`}
                      >
                        <p className="whitespace-pre-wrap">{msg.text}</p>

                        {msg.actions && msg.actions.length > 0 && (
                          <div className="mt-2.5 pt-2 border-t border-[#E5E2D9] dark:border-[#2C3547] flex flex-wrap gap-2">
                            {msg.actions.map((act, idx) => (
                              <button
                                key={idx}
                                type="button"
                                onClick={() => act.nodeId && onFocusNode(act.nodeId)}
                                className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline cursor-pointer"
                              >
                                <span>{act.label}</span>
                                <ArrowUpRight className="w-3 h-3" />
                              </button>
                            ))}
                          </div>
                        )}
                      </div>

                      {/* Thread controls row */}
                      <div className="flex items-center gap-3 mt-1 px-1 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                        {replies.length > 0 && (
                          <button
                            type="button"
                            onClick={() =>
                              setCollapsedThreads((prev) => ({
                                ...prev,
                                [msg.id]: !isCollapsed,
                              }))
                            }
                            className="inline-flex items-center gap-1 font-medium text-[#2563EB] dark:text-[#60A5FA] hover:underline cursor-pointer"
                          >
                            {isCollapsed ? (
                              <ChevronRight className="w-3 h-3" />
                            ) : (
                              <ChevronDown className="w-3 h-3" />
                            )}
                            <span>
                              {replies.length} {replies.length === 1 ? 'threaded reply' : 'threaded replies'}
                            </span>
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => {
                            setReplyingToId(isReplyingHere ? null : msg.id);
                            setThreadDraft('');
                          }}
                          className="inline-flex items-center gap-1 hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
                        >
                          <Reply className="w-3 h-3" />
                          <span>Reply in thread</span>
                        </button>
                      </div>
                    </div>

                    {/* Nested Threaded Replies */}
                    {replies.length > 0 && !isCollapsed && (
                      <div className="ml-3 pl-3 border-l-2 border-[#E5E2D9] dark:border-[#2A3346] space-y-2.5">
                        {replies.map((reply) => {
                          const rOp = reply.sender === 'operator';
                          return (
                            <div
                              key={reply.id}
                              className="rounded-lg bg-[#FAF9F6] dark:bg-[#11151E] border border-[#ECEAE3] dark:border-[#232A38] px-3 py-2 space-y-1"
                            >
                              <div className="flex items-center gap-1.5 text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
                                <CornerDownRight className="w-3 h-3 text-[#E05A47] shrink-0" />
                                <span className="font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                                  {rOp ? 'Operator' : 'Orchestrator'}
                                </span>
                                {reply.intentTag && (
                                  <>
                                    <span aria-hidden="true">·</span>
                                    <span className="text-[#0D9488] dark:text-[#2DD4BF]">
                                      {reply.intentTag}
                                    </span>
                                  </>
                                )}
                                <span aria-hidden="true">·</span>
                                <span>{reply.timestamp}</span>
                              </div>
                              <p className="text-xs leading-relaxed text-[#242B3A] dark:text-[#D5DCE8] whitespace-pre-wrap">
                                {reply.text}
                              </p>
                              {reply.actions && reply.actions.length > 0 && (
                                <div className="pt-1.5 flex flex-wrap gap-2">
                                  {reply.actions.map((act, idx) => (
                                    <button
                                      key={idx}
                                      type="button"
                                      onClick={() => act.nodeId && onFocusNode(act.nodeId)}
                                      className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline cursor-pointer"
                                    >
                                      <span>{act.label}</span>
                                      <ArrowUpRight className="w-3 h-3" />
                                    </button>
                                  ))}
                                </div>
                              )}
                            </div>
                          );
                        })}
                      </div>
                    )}

                    {/* Inline Thread Reply Composer */}
                    {isReplyingHere && (
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          handleThreadSubmit(msg);
                        }}
                        className="ml-3 pl-3 border-l-2 border-[#E05A47]/60 flex items-center gap-1.5"
                      >
                        <input
                          autoFocus
                          value={threadDraft}
                          onChange={(e) => setThreadDraft(e.target.value)}
                          placeholder="Ask follow-up in thread (won't alter active pods)..."
                          className="flex-1 text-xs px-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                        />
                        <button
                          type="submit"
                          disabled={!threadDraft.trim() || orchestratorThinking}
                          aria-label="Send thread reply"
                          className="p-1.5 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-40 text-white cursor-pointer"
                        >
                          <Send className="w-3.5 h-3.5" />
                        </button>
                      </form>
                    )}
                  </div>
                );
              })
            )}

            {orchestratorThinking && (
              <div className="flex items-center gap-2 text-xs text-[#5B6270] dark:text-[#94A0B8] py-1">
                <Loader2 className="w-3.5 h-3.5 animate-spin text-[#E05A47]" />
                <span>Orchestrator routing across connected client devices…</span>
              </div>
            )}
            <div ref={chatEndRef} />
          </div>

          {/* Context-Aware Agent & Action Suggestions */}
          {(contextSuggestions.agentSuggestions.length > 0 ||
            contextSuggestions.actionSuggestions.length > 0) && (
          <div className="px-3.5 pt-2.5 pb-1.5 border-t border-[#F0EEE8] dark:border-[#1E2430] space-y-2 bg-[#FAF9F7] dark:bg-[#10141C]">
            {contextSuggestions.agentSuggestions[0] && (
              <div className="flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040]">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 text-[11px] font-medium text-[#14171F] dark:text-[#F1F4F9]">
                    <Sparkles className="w-3 h-3 text-[#E05A47] shrink-0" />
                    <span className="truncate">
                      Suggest: {contextSuggestions.agentSuggestions[0].personaName}
                    </span>
                    <span className="text-[#8D93A0] font-mono text-[10px] shrink-0">
                      · {contextSuggestions.agentSuggestions[0].cliRuntime}
                    </span>
                  </div>
                  <div className="text-[10.5px] text-[#5B6270] dark:text-[#94A0B8] truncate pl-4.5">
                    {contextSuggestions.agentSuggestions[0].reason}
                  </div>
                </div>
                <button
                  type="button"
                  disabled={orchestratorThinking}
                  onClick={() =>
                    onSendOrchestrator(contextSuggestions.agentSuggestions[0].chatCommand)
                  }
                  className="inline-flex items-center gap-1 px-2 py-1 rounded-md bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-[11px] font-medium hover:opacity-90 disabled:opacity-40 whitespace-nowrap shrink-0 cursor-pointer"
                >
                  <UserPlus className="w-3 h-3" />
                  Add
                </button>
              </div>
            )}

            {contextSuggestions.actionSuggestions.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {contextSuggestions.actionSuggestions.map((act) => (
                  <button
                    key={act.id}
                    type="button"
                    onClick={() =>
                      onSendOrchestrator(act.prompt, {
                        goalId: goalFilterId !== 'all' ? goalFilterId : undefined,
                      })
                    }
                    disabled={orchestratorThinking}
                    className={`px-2.5 py-1 rounded-md text-[11px] font-medium transition-colors cursor-pointer disabled:opacity-40 ${
                      act.kind === 'disband'
                        ? 'bg-[#FEF2F2] dark:bg-[#2A161A] text-[#B91C1C] dark:text-[#FCA5A5] hover:bg-[#FEE2E2] dark:hover:bg-[#3A1C22]'
                        : act.kind === 'unblock'
                          ? 'bg-[#FFFBEB] dark:bg-[#261E11] text-[#B45309] dark:text-[#FCD34D] hover:bg-[#FEF3C7] dark:hover:bg-[#332714]'
                          : 'bg-white dark:bg-[#1B202C] border border-[#E5E2D9] dark:border-[#283040] text-[#374151] dark:text-[#CBD5E1] hover:border-[#E05A47]/60'
                    }`}
                  >
                    {act.label}
                  </button>
                ))}
              </div>
            )}
          </div>
          )}

          {/* Orchestrator Chat Composer */}
          <form onSubmit={handleChatSubmit} className="p-3 bg-white dark:bg-[#141821] space-y-1.5">
            <div className="rounded-xl border border-[#E5E2D9] dark:border-[#283040] bg-[#F7F6F3] dark:bg-[#0F1218] focus-within:border-[#E05A47] p-2 flex items-end gap-2">
              <textarea
                ref={chatInputRef}
                rows={2}
                value={chatInput}
                onChange={(e) => setChatInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey) {
                    e.preventDefault();
                    handleChatSubmit();
                  }
                }}
                placeholder="Ask a question (threaded), steer pods, close or disband goals/tasks..."
                className="flex-1 resize-none bg-transparent text-xs leading-relaxed text-[#14171F] dark:text-[#F1F4F9] outline-none placeholder:text-[#8D93A0]"
              />
              <button
                type="submit"
                disabled={!chatInput.trim() || orchestratorThinking}
                aria-label="Send to Orchestrator"
                className="w-8 h-8 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-40 text-white inline-flex items-center justify-center shrink-0 transition-colors cursor-pointer"
              >
                <Send className="w-3.5 h-3.5" />
              </button>
            </div>
            <p className="text-[11px] text-[#8D93A0] dark:text-[#636F85]">
              Questions reply threaded without interrupting pods · Commands control goals, teams &amp; layout.
            </p>
          </form>
        </div>
      )}

      {/* TAB 2: UNIFIED NEEDS YOU INBOX */}
      {activeTab === 'inbox' && (
        <div className="flex-1 flex flex-col min-h-0">
          <div className="px-4 py-2.5 border-b border-[#F0EEE8] dark:border-[#1E2430] flex items-center justify-between text-xs">
            <div className="flex items-center gap-4">
              <button
                type="button"
                onClick={() => setInboxFilter('open')}
                className={`font-medium transition-colors cursor-pointer ${
                  inboxFilter === 'open'
                    ? 'text-[#14171F] dark:text-[#F1F4F9] underline underline-offset-4 decoration-[#E05A47] decoration-2'
                    : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                }`}
              >
                Waiting ({openItems.length})
              </button>
              <button
                type="button"
                onClick={() => setInboxFilter('resolved')}
                className={`font-medium transition-colors cursor-pointer ${
                  inboxFilter === 'resolved'
                    ? 'text-[#14171F] dark:text-[#F1F4F9] underline underline-offset-4 decoration-[#E05A47] decoration-2'
                    : 'text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9]'
                }`}
              >
                Resolved ({resolvedItems.length})
              </button>
            </div>
            <span className="text-[11px] text-[#8D93A0]">Unified approval queue</span>
          </div>

          <div className="flex-1 overflow-y-auto divide-y divide-[#ECEAE3] dark:divide-[#232A38]">
            {visibleInbox.length === 0 ? (
              <div className="p-8 text-center space-y-2">
                <CheckCircle2 className="w-8 h-8 mx-auto text-[#16A34A] dark:text-[#4ADE80] opacity-80" />
                <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9]">
                  {inboxFilter === 'open' ? 'Inbox clear' : 'No resolved items yet'}
                </h4>
                <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                  {inboxFilter === 'open'
                    ? 'Every permission prompt, question, and review gate is resolved.'
                    : 'Approvals and decisions you complete will appear here.'}
                </p>
              </div>
            ) : (
              visibleInbox.map((item) => {
                const pinChecked = pinFlags[item.id] ?? item.kind === 'question';
                const replyVal = customReplies[item.id] ?? '';

                return (
                  <div key={item.id} className="p-4 space-y-3">
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <div className="flex items-center gap-1.5 text-[#5B6270] dark:text-[#94A0B8] min-w-0">
                        {item.kind === 'permission' ? (
                          <ShieldAlert className="w-3.5 h-3.5 text-[#D97706] shrink-0" />
                        ) : item.kind === 'diff_review' ? (
                          <FileCode2 className="w-3.5 h-3.5 text-[#2563EB] shrink-0" />
                        ) : (
                          <HelpCircle className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />
                        )}
                        <span className="font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
                          {item.agentName}
                        </span>
                        <span aria-hidden="true">·</span>
                        <span className="whitespace-nowrap">{item.createdAt}</span>
                      </div>

                      <button
                        type="button"
                        onClick={() => onFocusNode(item.nodeId)}
                        className="inline-flex items-center gap-1 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#E05A47] transition-colors whitespace-nowrap shrink-0 cursor-pointer"
                      >
                        <Crosshair className="w-3 h-3" />
                        Focus
                      </button>
                    </div>

                    <div className="space-y-1">
                      <h4 className="font-display text-sm font-semibold text-[#14171F] dark:text-[#F1F4F9] leading-snug">
                        {item.title}
                      </h4>
                      <p className="text-xs leading-relaxed text-[#5B6270] dark:text-[#94A0B8]">
                        {item.detail}
                      </p>
                    </div>

                    {item.commandPreview && (
                      <div className="rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#242C3B] px-3 py-2 flex items-start gap-2 font-mono text-[11px] text-[#1E2430] dark:text-[#D5DCE8]">
                        <Terminal className="w-3.5 h-3.5 mt-0.5 text-[#5B6270] shrink-0" />
                        <code className="break-all">{item.commandPreview}</code>
                      </div>
                    )}

                    {item.status === 'resolved' ? (
                      <div className="text-xs text-[#16A34A] dark:text-[#4ADE80] flex items-center gap-1.5">
                        <Check className="w-3.5 h-3.5 shrink-0" />
                        <span className="truncate">{item.resolution}</span>
                      </div>
                    ) : item.kind === 'permission' ? (
                      <div className="flex items-center gap-2 pt-1">
                        <button
                          type="button"
                          onClick={() =>
                            onResolveInbox(item.id, 'Allowed command execution', 'approve')
                          }
                          className="flex-1 px-3 py-2 rounded-lg bg-[#16A34A] hover:bg-[#15803D] text-white text-xs font-medium transition-colors cursor-pointer"
                        >
                          Allow once
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            onResolveInbox(item.id, 'Blocked command execution', 'deny')
                          }
                          className="px-3 py-2 rounded-lg border border-[#E5E2D9] dark:border-[#2C3547] text-xs font-medium text-[#5B6270] dark:text-[#CBD5E1] hover:border-[#DC2626] hover:text-[#DC2626] transition-colors cursor-pointer"
                        >
                          Deny
                        </button>
                      </div>
                    ) : item.kind === 'diff_review' ? (
                      <div className="flex items-center gap-2 pt-1">
                        <button
                          type="button"
                          onClick={() => onInspectDiff(item.nodeId)}
                          className="flex-1 px-3 py-2 rounded-lg border border-[#E5E2D9] dark:border-[#2C3547] text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] hover:bg-[#F7F6F3] dark:hover:bg-[#1E2430] transition-colors cursor-pointer"
                        >
                          Inspect output
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            onResolveInbox(item.id, 'Output approved from inbox', 'approve')
                          }
                          className="px-3 py-2 rounded-lg bg-[#16A34A] hover:bg-[#15803D] text-white text-xs font-medium transition-colors cursor-pointer"
                        >
                          Approve
                        </button>
                      </div>
                    ) : (
                      <div className="space-y-2 pt-0.5">
                        {item.options && (
                          <div className="space-y-1.5">
                            {item.options.map((opt) => (
                              <button
                                key={opt}
                                type="button"
                                onClick={() =>
                                  onResolveInbox(item.id, opt, 'answer', pinChecked)
                                }
                                className="w-full text-left px-3 py-2 rounded-lg border border-[#E5E2D9] dark:border-[#283040] hover:border-[#E05A47] dark:hover:border-[#E05A47] hover:bg-[#FAF7F5] dark:hover:bg-[#1D222E] text-xs text-[#14171F] dark:text-[#E2E8F0] transition-colors cursor-pointer"
                              >
                                {opt}
                              </button>
                            ))}
                          </div>
                        )}

                        <form
                          onSubmit={(e) => {
                            e.preventDefault();
                            if (!replyVal.trim()) return;
                            onResolveInbox(item.id, replyVal.trim(), 'answer', pinChecked);
                            setCustomReplies((prev) => ({ ...prev, [item.id]: '' }));
                          }}
                          className="flex items-center gap-1.5"
                        >
                          <input
                            value={replyVal}
                            onChange={(e) =>
                              setCustomReplies((prev) => ({
                                ...prev,
                                [item.id]: e.target.value,
                              }))
                            }
                            placeholder="Or type custom guidance..."
                            className="flex-1 text-xs px-2.5 py-1.5 rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
                          />
                          <button
                            type="submit"
                            aria-label="Send reply"
                            className="p-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white transition-colors cursor-pointer"
                          >
                            <Send className="w-3.5 h-3.5" />
                          </button>
                        </form>

                        <label className="flex items-center gap-2 text-[11px] text-[#5B6270] dark:text-[#94A0B8] cursor-pointer select-none">
                          <input
                            type="checkbox"
                            checked={pinChecked}
                            onChange={(e) =>
                              setPinFlags((prev) => ({
                                ...prev,
                                [item.id]: e.target.checked,
                              }))
                            }
                            className="rounded accent-[#E05A47]"
                          />
                          Pin answer to Shared Team Memory
                        </label>
                      </div>
                    )}
                  </div>
                );
              })
            )}
          </div>
        </div>
      )}

      {/* TAB 3: LIVE TEAM FEED & MEMORY BROADCAST */}
      {activeTab === 'feed' && (
        <div className="flex-1 flex flex-col min-h-0">
          <div className="p-3 border-b border-[#F0EEE8] dark:border-[#1E2430]">
            <div className="relative">
              <Search className="w-3.5 h-3.5 text-[#8D93A0] absolute left-2.5 top-1/2 -translate-y-1/2" />
              <input
                value={feedQuery}
                onChange={(e) => setFeedQuery(e.target.value)}
                placeholder="Filter handoffs, steering, devices..."
                className="w-full pl-8 pr-3 py-1.5 text-xs rounded-lg bg-[#F7F6F3] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
              />
            </div>
          </div>

          <div className="flex-1 overflow-y-auto divide-y divide-[#F0EEE8] dark:divide-[#1E2430]">
            {filteredFeed.length === 0 ? (
              <div className="p-8 text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
                No matching activity found.
              </div>
            ) : (
              filteredFeed.map((act) => (
                <div
                  key={act.id}
                  onClick={() => act.nodeId && onFocusNode(act.nodeId)}
                  className={`px-4 py-3 space-y-1 transition-colors ${
                    act.nodeId
                      ? 'hover:bg-[#F7F6F3] dark:hover:bg-[#1B202C] cursor-pointer'
                      : ''
                  }`}
                >
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
                      {act.actor}{' '}
                      <span className="font-normal text-[#5B6270] dark:text-[#94A0B8]">
                        {act.action}
                      </span>
                    </span>
                    <span className="text-[11px] font-mono-tabular text-[#8D93A0] whitespace-nowrap shrink-0">
                      {act.timestamp}
                    </span>
                  </div>
                  <p className="text-xs text-[#5B6270] dark:text-[#94A0B8] leading-relaxed">
                    {act.detail}
                  </p>
                </div>
              ))
            )}
          </div>

          <form
            onSubmit={handleQuickMemorySubmit}
            className="p-3 border-t border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F7] dark:bg-[#10141C] space-y-2"
          >
            <div className="flex items-center gap-1.5 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8]">
              <BookOpen className="w-3.5 h-3.5 text-[#0D9488] dark:text-[#2DD4BF]" />
              Broadcast rule to Shared Team Memory
            </div>
            <div className="flex items-center gap-1.5">
              <input
                value={quickMemory}
                onChange={(e) => setQuickMemory(e.target.value)}
                placeholder="Pin a global rule for all pods..."
                className="flex-1 text-xs px-2.5 py-1.5 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] outline-none focus:border-[#E05A47]"
              />
              <button
                type="submit"
                className="px-3 py-1.5 rounded-lg bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-xs font-medium hover:opacity-90 transition-opacity cursor-pointer"
              >
                Pin
              </button>
            </div>
          </form>
        </div>
      )}
    </aside>
  );
};
