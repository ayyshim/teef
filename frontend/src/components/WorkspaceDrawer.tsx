import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  BookOpen,
  Bot,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  CornerDownRight,
  Crosshair,
  FileCode2,
  FileText,
  Folder,
  FolderGit2,
  HelpCircle,
  Hourglass,
  Inbox,
  Laptop,
  Layers,
  Loader2,
  MessageSquareText,
  Paperclip,
  Reply,
  Search,
  Send,
  ShieldAlert,
  Sparkles,
  StickyNote,
  Terminal,
  UserPlus,
  X,
} from 'lucide-react';
import { computeContextAwareSuggestions } from '../engine/simulator';
import { DeviceFileEntry, hubApi } from '../lib/api';
import {
  buildMentionSuggestions,
  getDeviceHandle,
  matchDeviceByHandle,
  MentionSuggestionItem,
  parseActiveChatMention,
} from '../lib/mentions';
import {
  formatMentionTag,
  getAttachmentMentionTag,
  getShortId,
  MentionPrefix,
} from '../lib/shortId';
import { AttachButton, AttachmentChips, useAttachments } from './AttachmentComposer';
import { ChatMarkdown } from './ChatMarkdown';
import { ShortIdBadge } from './ShortIdBadge';
import {
  ActivityItem,
  AgentNode,
  AgentTeam,
  Board,
  ChatMessage,
  ClientDevice,
  GoalNode,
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
  orchestratorThinkingSteps: string[];
  inboxItems: InboxItem[];
  activities: ActivityItem[];
  onTabChange: (tab: DrawerTab) => void;
  onClose: () => void;
  onClearChatSeed: () => void;
  attachmentsEnabled: boolean;
  onSendOrchestrator: (
    text: string,
    options?: { replyToMessageId?: string; goalId?: string; attachmentIds?: string[] }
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

interface DismissedSuggestionsState {
  hidden: boolean;
  agentIds: string[];
  actionIds: string[];
}

const EMPTY_DISMISSED: DismissedSuggestionsState = {
  hidden: false,
  agentIds: [],
  actionIds: [],
};

function renderMentionKindIcon(prefix: MentionPrefix) {
  switch (prefix) {
    case 'g':
      return <Layers className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />;
    case 't':
      return <Bot className="w-3.5 h-3.5 text-[#2563EB] dark:text-[#60A5FA] shrink-0" />;
    case 'n':
      return <StickyNote className="w-3.5 h-3.5 text-[#D97706] dark:text-[#FBBF24] shrink-0" />;
    case 'o':
      return <FileCode2 className="w-3.5 h-3.5 text-[#0D9488] dark:text-[#2DD4BF] shrink-0" />;
    case 'a':
      return <Paperclip className="w-3.5 h-3.5 text-[#7C3AED] dark:text-[#A78BFA] shrink-0" />;
  }
}

function loadDismissedSuggestions(boardId: string): DismissedSuggestionsState {
  try {
    const raw = window.localStorage.getItem(`teef:dismissed-suggestions:${boardId}`);
    if (!raw) return EMPTY_DISMISSED;
    const parsed = JSON.parse(raw) as Partial<DismissedSuggestionsState>;
    return {
      hidden: Boolean(parsed.hidden),
      agentIds: Array.isArray(parsed.agentIds) ? parsed.agentIds : [],
      actionIds: Array.isArray(parsed.actionIds) ? parsed.actionIds : [],
    };
  } catch {
    return EMPTY_DISMISSED;
  }
}

function saveDismissedSuggestions(boardId: string, state: DismissedSuggestionsState) {
  try {
    window.localStorage.setItem(`teef:dismissed-suggestions:${boardId}`, JSON.stringify(state));
  } catch {
    // ignore storage quota errors
  }
}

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
  orchestratorThinkingSteps,
  inboxItems,
  activities,
  onTabChange,
  onClose,
  onClearChatSeed,
  attachmentsEnabled,
  onSendOrchestrator,
  onOpenStudioTab,
  onFocusNode,
  onInspectDiff,
  onResolveInbox,
  onPinMemory,
}) => {
  const [chatInput, setChatInput] = useState('');
  const [chatCursor, setChatCursor] = useState(0);
  const [mentionDismissedToken, setMentionDismissedToken] = useState<string | null>(null);
  const [mentionIndex, setMentionIndex] = useState(0);
  const [mentionFiles, setMentionFiles] = useState<DeviceFileEntry[]>([]);
  const [mentionLoading, setMentionLoading] = useState(false);
  const [mentionFallback, setMentionFallback] = useState(false);
  const [mentionDeviceOnline, setMentionDeviceOnline] = useState(true);
  const mentionReqSeqRef = useRef(0);

  const [dismissedSuggestions, setDismissedSuggestions] = useState<DismissedSuggestionsState>(() =>
    loadDismissedSuggestions(board.id)
  );
  const [chatFilter, setChatFilter] = useState<ChatFilterMode>('all');
  const [goalFilterId, setGoalFilterId] = useState<string>('all');
  const attachments = useAttachments({
    workspaceId: board.id,
    source: 'orchestrator_chat',
    enabled: attachmentsEnabled,
  });
  const [collapsedThreads, setCollapsedThreads] = useState<Record<string, boolean>>({});
  const [replyingToId, setReplyingToId] = useState<string | null>(null);
  const [threadDraft, setThreadDraft] = useState('');

  const CHAT_PAGE_SIZE = 20;
  const [visibleGroupCount, setVisibleGroupCount] = useState(CHAT_PAGE_SIZE);
  const [expandedTraces, setExpandedTraces] = useState<Record<string, boolean>>({});
  const [liveMonitorOpen, setLiveMonitorOpen] = useState(true);
  const [expandedMonitorPods, setExpandedMonitorPods] = useState<Record<string, boolean>>({});
  const chatScrollRef = useRef<HTMLDivElement>(null);
  const chatContentRef = useRef<HTMLDivElement>(null);
  const isNearBottomRef = useRef(true);
  const prependAnchorRef = useRef<{ scrollHeight: number; scrollTop: number } | null>(null);
  const prevThinkingRef = useRef(false);
  const chatReadyRef = useRef(false);

  const [inboxFilter, setInboxFilter] = useState<'open' | 'resolved'>('open');
  const [customReplies, setCustomReplies] = useState<Record<string, string>>({});
  const [pinFlags, setPinFlags] = useState<Record<string, boolean>>({});
  const [feedQuery, setFeedQuery] = useState('');
  const [quickMemory, setQuickMemory] = useState('');
  const chatEndRef = useRef<HTMLDivElement>(null);
  const chatInputRef = useRef<HTMLTextAreaElement>(null);
  const mentionListRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setDismissedSuggestions(loadDismissedSuggestions(board.id));
    setVisibleGroupCount(CHAT_PAGE_SIZE);
    isNearBottomRef.current = true;
  }, [board.id]);

  useEffect(() => {
    setVisibleGroupCount(CHAT_PAGE_SIZE);
    isNearBottomRef.current = true;
  }, [chatFilter, goalFilterId]);

  const updateDismissedSuggestions = (
    updater: (prev: DismissedSuggestionsState) => DismissedSuggestionsState
  ) => {
    setDismissedSuggestions((prev) => {
      const next = updater(prev);
      saveDismissedSuggestions(board.id, next);
      return next;
    });
  };

  useEffect(() => {
    if (chatSeedText) {
      setChatInput(chatSeedText);
      setChatCursor(chatSeedText.length);
      onClearChatSeed();
      window.setTimeout(() => chatInputRef.current?.focus(), 40);
    }
  }, [chatSeedText, onClearChatSeed]);

  useLayoutEffect(() => {
    const anchor = prependAnchorRef.current;
    const el = chatScrollRef.current;
    if (anchor && el) {
      el.scrollTop = anchor.scrollTop + (el.scrollHeight - anchor.scrollHeight);
      prependAnchorRef.current = null;
    }
  }, [visibleGroupCount]);

  // Always snap immediately to the bottom when opening chat, switching tabs/boards, or changing filters
  useLayoutEffect(() => {
    if (!open || activeTab !== 'orchestrator') {
      chatReadyRef.current = false;
      return;
    }
    const el = chatScrollRef.current;
    if (!el) return;
    isNearBottomRef.current = true;
    el.scrollTop = el.scrollHeight;
    chatReadyRef.current = true;
    const raf = window.requestAnimationFrame(() => {
      if (chatScrollRef.current && isNearBottomRef.current && !prependAnchorRef.current) {
        chatScrollRef.current.scrollTop = chatScrollRef.current.scrollHeight;
      }
    });
    return () => window.cancelAnimationFrame(raf);
  }, [open, activeTab, board.id, chatFilter, goalFilterId]);

  const lastChatMsg = chatMessages[chatMessages.length - 1];
  const lastChatSignature = lastChatMsg
    ? `${lastChatMsg.id}:${lastChatMsg.text.length}`
    : '';

  // Keep pinned to bottom on new messages or orchestrator progress while user is near bottom
  useEffect(() => {
    const justStartedThinking = orchestratorThinking && !prevThinkingRef.current;
    prevThinkingRef.current = orchestratorThinking;
    if (!open || activeTab !== 'orchestrator' || replyingToId || prependAnchorRef.current) return;
    if (isNearBottomRef.current || justStartedThinking) {
      const el = chatScrollRef.current;
      if (el) {
        isNearBottomRef.current = true;
        el.scrollTop = el.scrollHeight;
      }
    }
  }, [
    open,
    activeTab,
    chatMessages.length,
    lastChatSignature,
    orchestratorThinking,
    orchestratorThinkingSteps.length,
    replyingToId,
  ]);

  // Stay pinned to bottom when async content or layout resizes the chat container
  useEffect(() => {
    if (!open || activeTab !== 'orchestrator') return;
    const scrollEl = chatScrollRef.current;
    const contentEl = chatContentRef.current;
    if (!scrollEl || !contentEl || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(() => {
      if (isNearBottomRef.current && !prependAnchorRef.current && !replyingToId) {
        scrollEl.scrollTop = scrollEl.scrollHeight;
      }
    });
    ro.observe(scrollEl);
    ro.observe(contentEl);
    return () => ro.disconnect();
  }, [open, activeTab, board.id, replyingToId]);

  const activeMention = useMemo(() => {
    const parsed = parseActiveChatMention(chatInput, chatCursor);
    if (!parsed) return null;
    const rawTok = chatInput.slice(parsed.start, parsed.end);
    if (mentionDismissedToken === rawTok) return null;
    return parsed;
  }, [chatInput, chatCursor, mentionDismissedToken]);

  const matchedMentionDevice = useMemo(() => {
    if (!activeMention || activeMention.stage !== 'path') return undefined;
    return matchDeviceByHandle(activeMention.deviceHandle, devices);
  }, [activeMention, devices]);

  const mentionOptions = useMemo(() => {
    if (!activeMention || activeMention.stage !== 'mention') return [];
    return buildMentionSuggestions(activeMention, board, devices);
  }, [activeMention, board, devices]);

  useEffect(() => {
    setMentionIndex(0);
  }, [
    activeMention?.stage,
    activeMention?.stage === 'mention' ? activeMention.query : activeMention?.deviceHandle,
    activeMention?.stage === 'path' ? activeMention.pathQuery : '',
  ]);

  useEffect(() => {
    if (!activeMention) return;
    const activeEl = mentionListRef.current?.querySelector<HTMLElement>('[aria-selected="true"]');
    activeEl?.scrollIntoView({ block: 'nearest' });
  }, [mentionIndex, activeMention?.stage]);

  useEffect(() => {
    if (!activeMention || activeMention.stage !== 'path' || !matchedMentionDevice) {
      setMentionFiles([]);
      setMentionLoading(false);
      setMentionFallback(false);
      return;
    }
    const seq = ++mentionReqSeqRef.current;
    setMentionLoading(true);
    const timer = window.setTimeout(() => {
      void hubApi
        .listDeviceFiles(matchedMentionDevice.id, activeMention.pathQuery, 30)
        .then((res) => {
          if (seq !== mentionReqSeqRef.current) return;
          setMentionFiles(res.entries ?? []);
          setMentionFallback(Boolean(res.fallback));
          setMentionDeviceOnline(Boolean(res.online));
          setMentionLoading(false);
        })
        .catch(() => {
          if (seq !== mentionReqSeqRef.current) return;
          setMentionFiles([]);
          setMentionFallback(true);
          setMentionDeviceOnline(matchedMentionDevice.status !== 'offline');
          setMentionLoading(false);
        });
    }, 90);
    return () => window.clearTimeout(timer);
  }, [
    activeMention?.stage,
    activeMention?.stage === 'path' ? activeMention.pathQuery : '',
    matchedMentionDevice?.id,
    matchedMentionDevice?.status,
  ]);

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

  const visibleAgentSuggestions = contextSuggestions.agentSuggestions.filter(
    (s) => !dismissedSuggestions.agentIds.includes(s.id)
  );
  const visibleActionSuggestions = contextSuggestions.actionSuggestions.filter(
    (a) => !dismissedSuggestions.actionIds.includes(a.id)
  );
  const hasAnyRawSuggestions =
    contextSuggestions.agentSuggestions.length > 0 ||
    contextSuggestions.actionSuggestions.length > 0;
  const showSuggestionsBar =
    !dismissedSuggestions.hidden &&
    (visibleAgentSuggestions.length > 0 || visibleActionSuggestions.length > 0);
  const hasDismissedAny =
    dismissedSuggestions.hidden ||
    dismissedSuggestions.agentIds.length > 0 ||
    dismissedSuggestions.actionIds.length > 0;

  const replaceActiveMention = (replacement: string) => {
    if (!activeMention) return;
    const before = chatInput.slice(0, activeMention.start);
    const after = chatInput.slice(activeMention.end);
    const next = `${before}${replacement}${after}`;
    const nextPos = before.length + replacement.length;
    setChatInput(next);
    setChatCursor(nextPos);
    setMentionDismissedToken(null);
    window.requestAnimationFrame(() => {
      if (chatInputRef.current) {
        chatInputRef.current.focus();
        chatInputRef.current.setSelectionRange(nextPos, nextPos);
      }
    });
  };

  const handleSelectMentionSuggestion = (item: MentionSuggestionItem) => {
    if (item.kind === 'entity') {
      replaceActiveMention(`${item.entity.tag} `);
    } else {
      replaceActiveMention(`@${item.handle}>`);
    }
  };

  const handleSelectMentionEntry = (entry: DeviceFileEntry, forceFinish = false) => {
    if (!activeMention || activeMention.stage !== 'path') return;
    const handle = matchedMentionDevice
      ? getDeviceHandle(matchedMentionDevice)
      : activeMention.deviceHandle;
    const cleanPath = entry.path.replace(/\/+$/, '');
    if (entry.isDir && !forceFinish) {
      replaceActiveMention(`@${handle}>${cleanPath}/`);
    } else {
      replaceActiveMention(`@${handle}>${cleanPath}${entry.isDir ? '/' : ''} `);
    }
  };

  const handleChatSubmit = (e?: React.FormEvent) => {
    e?.preventDefault();
    if ((!chatInput.trim() && attachments.ids.length === 0) || orchestratorThinking || attachments.uploading) return;
    isNearBottomRef.current = true;
    onSendOrchestrator(chatInput.trim(), {
      goalId: goalFilterId !== 'all' ? goalFilterId : undefined,
      attachmentIds: attachments.ids.length > 0 ? attachments.ids : undefined,
    });
    attachments.clear();
    setChatInput('');
    setChatCursor(0);
    setMentionDismissedToken(null);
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

          {/* Live Goal & Task Execution Monitor (real-time pod telemetry right inside Orchestrator chat) */}
          {(() => {
            const liveGoals = board.nodes.filter((n): n is GoalNode => n.type === 'goal');
            const liveAgents = board.nodes.filter((n): n is AgentNode => n.type === 'agent');
            if (liveAgents.length === 0 && liveGoals.length === 0) return null;

            const activeCount = liveAgents.filter(
              (a) => a.status === 'running' || a.status === 'revising'
            ).length;
            const queuedCount = liveAgents.filter(
              (a) => a.status === 'queued' || a.status === 'paused' || (a.status === 'needs_you' || a.status === 'waiting_human')
            ).length;
            const alertCount = liveAgents.filter(
              (a) => a.status === 'error' || a.status === 'stuck'
            ).length;
            const doneCount = liveAgents.filter(
              (a) => a.status === 'done' || a.status === 'approved'
            ).length;

            const goalOwnedPodIds = new Set(liveGoals.flatMap((g) => g.spawnedTaskIds));
            const standaloneAgents = liveAgents.filter((a) => !goalOwnedPodIds.has(a.id));

            const fmtSec = (sec: number) => {
              if (sec <= 0) return '0s';
              const m = Math.floor(sec / 60);
              const s = sec % 60;
              return m > 0 ? `${m}m ${String(s).padStart(2, '0')}s` : `${s}s`;
            };

            const renderPodRow = (pod: AgentNode) => {
              const stepsDone = pod.steps.filter((s) => s.done).length;
              const stepsTotal = pod.steps.length;
              const latestTerm =
                pod.terminalLines && pod.terminalLines.length > 0
                  ? pod.terminalLines[pod.terminalLines.length - 1].text
                  : pod.logs[pod.logs.length - 1] || '';
              const liveLine =
                pod.status === 'error'
                  ? pod.errorMessage || pod.waitingOn || latestTerm
                  : (pod.status === 'stuck' || pod.status === 'queued' || pod.status === 'paused' || (pod.status === 'needs_you' || pod.status === 'waiting_human')) &&
                      pod.waitingOn
                    ? pod.waitingOn
                    : pod.status === 'done' && pod.resultSummary
                      ? pod.resultSummary.split('\n')[0]
                      : latestTerm || 'Starting…';
              const isExpanded = Boolean(expandedMonitorPods[pod.id]);
              const remSec =
                pod.estimatedSeconds && pod.estimatedSeconds > pod.elapsedSeconds
                  ? pod.estimatedSeconds - pod.elapsedSeconds
                  : 0;

              return (
                <div
                  key={pod.id}
                  className="rounded-lg bg-white dark:bg-[#161B25] border border-[#E7E4DC] dark:border-[#262E3E] px-2.5 py-1.5 space-y-1"
                >
                  <div className="flex items-center justify-between gap-1.5 text-[11px]">
                    <div className="flex items-center gap-1.5 min-w-0">
                      {pod.status === 'running' || pod.status === 'revising' ? (
                        <Loader2 className="w-3 h-3 animate-spin text-[#2563EB] dark:text-[#60A5FA] shrink-0" />
                      ) : pod.status === 'error' ? (
                        <AlertTriangle className="w-3 h-3 text-[#DC2626] shrink-0" />
                      ) : pod.status === 'stuck' ? (
                        <Hourglass className="w-3 h-3 text-[#EA580C] animate-pulse shrink-0" />
                      ) : pod.status === 'done' || pod.status === 'approved' ? (
                        <CheckCircle2 className="w-3 h-3 text-[#16A34A] shrink-0" />
                      ) : (
                        <Clock className="w-3 h-3 text-[#D97706] shrink-0" />
                      )}
                      <button
                        type="button"
                        onClick={() => onFocusNode(pod.id)}
                        className="font-semibold text-[#14171F] dark:text-[#F1F4F9] hover:text-[#E05A47] truncate cursor-pointer text-left"
                        title={`${pod.persona} — ${pod.title}`}
                      >
                        {pod.persona}
                        <span className="font-normal text-[#5B6270] dark:text-[#94A0B8]">
                          {' '}· {pod.title}
                        </span>
                      </button>
                      <ShortIdBadge tag={formatMentionTag('t', getShortId(pod, 'agent'))} />
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0 font-mono text-[10px] text-[#6D7483] dark:text-[#8692A8]">
                      {stepsTotal > 0 && (
                        <span>
                          {stepsDone}/{stepsTotal}
                        </span>
                      )}
                      <span>{fmtSec(pod.elapsedSeconds)}</span>
                      {remSec > 0 && pod.status !== 'done' && pod.status !== 'approved' && (
                        <span>~{Math.max(1, Math.round(remSec / 60))}m</span>
                      )}
                      {pod.filesTouched > 0 && <span>{pod.filesTouched}f</span>}
                      <button
                        type="button"
                        onClick={() =>
                          setExpandedMonitorPods((prev) => ({
                            ...prev,
                            [pod.id]: !prev[pod.id],
                          }))
                        }
                        aria-label={`Toggle live stream for ${pod.persona}`}
                        className="p-0.5 rounded hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] cursor-pointer"
                      >
                        {isExpanded ? (
                          <ChevronDown className="w-3 h-3" />
                        ) : (
                          <ChevronRight className="w-3 h-3" />
                        )}
                      </button>
                    </div>
                  </div>
                  <div
                    className={`text-[10.5px] font-mono truncate pl-4.5 ${
                      pod.status === 'error'
                        ? 'text-[#DC2626] dark:text-[#F87171]'
                        : pod.status === 'stuck'
                          ? 'text-[#EA580C] dark:text-[#FB923C]'
                          : pod.status === 'queued' || pod.status === 'paused' || (pod.status === 'needs_you' || pod.status === 'waiting_human')
                            ? 'text-[#B45309] dark:text-[#FBBF24]'
                            : 'text-[#5B6270] dark:text-[#94A0B8]'
                    }`}
                    title={liveLine}
                  >
                    {liveLine}
                  </div>
                  {isExpanded && (
                    <div className="mt-1 ml-4 pl-2 border-l border-[#E5E2D9] dark:border-[#2C3547] space-y-1">
                      {(pod.terminalLines ?? []).slice(-5).map((tl) => (
                        <div
                          key={tl.id}
                          className="text-[10px] font-mono text-[#5B6270] dark:text-[#94A0B8] leading-snug break-words"
                        >
                          <span className="opacity-60 mr-1.5">{tl.time}</span>
                          <span
                            className={
                              tl.kind === 'warn'
                                ? 'text-[#D97706] dark:text-[#FBBF24]'
                                : tl.kind === 'ok'
                                  ? 'text-[#16A34A] dark:text-[#4ADE80]'
                                  : tl.kind === 'patch'
                                    ? 'text-[#2563EB] dark:text-[#60A5FA]'
                                    : ''
                            }
                          >
                            {tl.text}
                          </span>
                        </div>
                      ))}
                      {pod.resultSummary && (
                        <div className="text-[10.5px] text-[#14171F] dark:text-[#E2E8F0] pt-1 border-t border-[#ECEAE3] dark:border-[#232A38] whitespace-pre-wrap line-clamp-4">
                          {pod.resultSummary}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              );
            };

            return (
              <div className="border-b border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F6] dark:bg-[#11151E]">
                <button
                  type="button"
                  onClick={() => setLiveMonitorOpen((v) => !v)}
                  className="w-full px-3.5 py-2 flex items-center justify-between gap-2 text-[11px] hover:bg-[#F3F1EB] dark:hover:bg-[#161B26] transition-colors cursor-pointer"
                >
                  <div className="flex items-center gap-1.5 min-w-0">
                    {alertCount > 0 ? (
                      <span className="w-2 h-2 rounded-full bg-[#DC2626] animate-pulse shrink-0" />
                    ) : activeCount > 0 ? (
                      <span className="w-2 h-2 rounded-full bg-[#2563EB] animate-pulse shrink-0" />
                    ) : queuedCount > 0 ? (
                      <span className="w-2 h-2 rounded-full bg-[#D97706] shrink-0" />
                    ) : (
                      <span className="w-2 h-2 rounded-full bg-[#16A34A] shrink-0" />
                    )}
                    <span className="font-semibold text-[#14171F] dark:text-[#F1F4F9] truncate">
                      Live Goals & Tasks
                    </span>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0 font-mono text-[10.5px] text-[#5B6270] dark:text-[#94A0B8]">
                    {activeCount > 0 && <span className="text-[#2563EB] dark:text-[#60A5FA]">{activeCount} active</span>}
                    {queuedCount > 0 && <span className="text-[#D97706] dark:text-[#FBBF24]">{queuedCount} waiting</span>}
                    {alertCount > 0 && <span className="text-[#DC2626] dark:text-[#F87171]">{alertCount} alert</span>}
                    {doneCount > 0 && <span className="text-[#16A34A] dark:text-[#4ADE80]">{doneCount} done</span>}
                    {liveMonitorOpen ? (
                      <ChevronDown className="w-3.5 h-3.5" />
                    ) : (
                      <ChevronRight className="w-3.5 h-3.5" />
                    )}
                  </div>
                </button>
                {liveMonitorOpen && (
                  <div className="px-3 pb-2.5 space-y-2 max-h-56 overflow-y-auto">
                    {liveGoals.map((g) => {
                      const pods = g.spawnedTaskIds
                        .map((id) => liveAgents.find((a) => a.id === id))
                        .filter((a): a is AgentNode => Boolean(a));
                      const gDone = pods.filter((p) => p.status === 'done' || p.status === 'approved').length;
                      return (
                        <div key={g.id} className="space-y-1">
                          <div className="flex items-center justify-between gap-2 px-1 text-[10.5px]">
                            <div className="flex items-center gap-1.5 min-w-0">
                              <button
                                type="button"
                                onClick={() => onFocusNode(g.id)}
                                className="font-semibold text-[#2563EB] dark:text-[#60A5FA] hover:underline truncate cursor-pointer"
                              >
                                Goal: {g.title}
                              </button>
                              <ShortIdBadge tag={formatMentionTag('g', getShortId(g, 'goal'))} />
                            </div>
                            <span className="font-mono text-[#6D7483] dark:text-[#8692A8] shrink-0">
                              {gDone}/{pods.length}
                              {g.estimatedSeconds ? ` · ~${Math.max(1, Math.round(g.estimatedSeconds / 60))}m` : ''}
                            </span>
                          </div>
                          <div className="space-y-1">{pods.map(renderPodRow)}</div>
                        </div>
                      );
                    })}
                    {standaloneAgents.length > 0 && (
                      <div className="space-y-1">
                        {liveGoals.length > 0 && (
                          <div className="px-1 text-[10px] font-medium uppercase tracking-wider text-[#8D93A0]">
                            Independent Tasks
                          </div>
                        )}
                        {standaloneAgents.map(renderPodRow)}
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })()}

          {/* Chat Transcript with Nested Threads (Lazy-loaded, last 20 first) */}
          {(() => {
            const hiddenCount = Math.max(0, threadedGroups.length - visibleGroupCount);
            const visibleGroups = hiddenCount > 0 ? threadedGroups.slice(hiddenCount) : threadedGroups;
            const loadOlder = () => {
              if (hiddenCount <= 0) return;
              const el = chatScrollRef.current;
              if (el) {
                prependAnchorRef.current = {
                  scrollHeight: el.scrollHeight,
                  scrollTop: el.scrollTop,
                };
              }
              setVisibleGroupCount((prev) => prev + CHAT_PAGE_SIZE);
            };
            const handleChatScroll = (e: React.UIEvent<HTMLDivElement>) => {
              const el = e.currentTarget;
              if (!chatReadyRef.current) return;
              isNearBottomRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 140;
              if (el.scrollTop < 48 && hiddenCount > 0 && !prependAnchorRef.current) {
                loadOlder();
              }
            };
            return (
          <div
            ref={chatScrollRef}
            onScroll={handleChatScroll}
            className="flex-1 overflow-y-auto p-4"
          >
            <div ref={chatContentRef} className="space-y-4">
            {hiddenCount > 0 && (
              <div className="flex justify-center">
                <button
                  type="button"
                  onClick={loadOlder}
                  className="px-3 py-1 rounded-full text-[11px] font-medium bg-[#F2F0EB] dark:bg-[#1B202C] border border-[#E5E2D9] dark:border-[#283040] text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] transition-colors cursor-pointer"
                >
                  Load earlier messages ({hiddenCount} older)
                </button>
              </div>
            )}
            {visibleGroups.length === 0 ? (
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
              visibleGroups.map(({ msg, replies }) => {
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
                        {!isOperator && msg.thinkingSteps && msg.thinkingSteps.length > 0 && (
                          <div className="mb-2 pb-1.5 border-b border-[#E5E2D9]/80 dark:border-[#2C3547]">
                            <button
                              type="button"
                              onClick={() =>
                                setExpandedTraces((prev) => ({
                                  ...prev,
                                  [msg.id]: !prev[msg.id],
                                }))
                              }
                              className="inline-flex items-center gap-1 text-[10.5px] font-medium text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
                            >
                              {expandedTraces[msg.id] ? (
                                <ChevronDown className="w-3 h-3" />
                              ) : (
                                <ChevronRight className="w-3 h-3" />
                              )}
                              <span>Orchestrator trace · {msg.thinkingSteps.length} steps</span>
                            </button>
                            {expandedTraces[msg.id] && (
                              <ul className="mt-1.5 space-y-1 pl-1">
                                {msg.thinkingSteps.map((step, idx) => (
                                  <li
                                    key={idx}
                                    className="flex items-start gap-1.5 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8] font-mono leading-snug"
                                  >
                                    <CheckCircle2 className="w-3 h-3 text-[#16A34A] shrink-0 mt-0.5" />
                                    <span className="break-words">{step}</span>
                                  </li>
                                ))}
                              </ul>
                            )}
                          </div>
                        )}
                        <ChatMarkdown text={msg.text} isOperator={isOperator} />

                        {msg.attachmentIds && msg.attachmentIds.length > 0 && (
                          <div className="mt-2 flex flex-wrap gap-1.5">
                            {msg.attachmentIds.map((attId) => {
                              const att = (board.attachments ?? []).find(
                                (a) => a.id === attId || a.shortId === attId
                              );
                              const tag = att
                                ? getAttachmentMentionTag(att)
                                : formatMentionTag('a', attId);
                              return (
                                <div
                                  key={attId}
                                  className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-[11px] border ${
                                    isOperator
                                      ? 'bg-white/10 dark:bg-black/10 border-white/20 dark:border-black/15'
                                      : 'bg-white dark:bg-[#141821] border-[#E5E2D9] dark:border-[#2C3547]'
                                  }`}
                                >
                                  <span className="truncate max-w-[140px]">
                                    {att?.fileName ?? attId}
                                  </span>
                                  <ShortIdBadge tag={tag} />
                                </div>
                              );
                            })}
                          </div>
                        )}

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
                              <div className="text-xs leading-relaxed text-[#242B3A] dark:text-[#D5DCE8]">
                                <ChatMarkdown text={reply.text} isOperator={false} />
                              </div>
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
              <div className="rounded-xl bg-[#FAF9F6] dark:bg-[#141923] border border-[#E5E2D9] dark:border-[#283040] px-3.5 py-2.5 space-y-2">
                <div className="flex items-center justify-between gap-2 text-xs font-medium text-[#14171F] dark:text-[#F1F4F9]">
                  <span className="inline-flex items-center gap-2">
                    <Loader2 className="w-3.5 h-3.5 animate-spin text-[#E05A47]" />
                    <span>Orchestrator is thinking…</span>
                  </span>
                  {orchestratorThinkingSteps.length > 0 && (
                    <span className="text-[10.5px] font-mono text-[#8D93A0]">
                      {orchestratorThinkingSteps.length} {orchestratorThinkingSteps.length === 1 ? 'step' : 'steps'}
                    </span>
                  )}
                </div>
                {orchestratorThinkingSteps.length > 0 && (
                  <ul className="space-y-1 pl-0.5 max-h-36 overflow-y-auto">
                    {orchestratorThinkingSteps.map((step, idx) => {
                      const isLatest = idx === orchestratorThinkingSteps.length - 1;
                      return (
                        <li
                          key={`${idx}-${step.slice(0, 24)}`}
                          className={`flex items-start gap-1.5 text-[11px] font-mono leading-snug ${
                            isLatest
                              ? 'text-[#14171F] dark:text-[#F1F4F9]'
                              : 'text-[#6D7483] dark:text-[#8692A8]'
                          }`}
                        >
                          {isLatest ? (
                            <span className="w-2 h-2 rounded-full bg-[#E05A47] animate-pulse shrink-0 mt-1 ml-0.5 mr-0.5" />
                          ) : (
                            <CheckCircle2 className="w-3 h-3 text-[#16A34A] shrink-0 mt-0.5" />
                          )}
                          <span className="break-words">{step}</span>
                        </li>
                      );
                    })}
                  </ul>
                )}
              </div>
            )}
            <div ref={chatEndRef} />
            </div>
          </div>
            );
          })()}

          {/* Context-Aware Agent & Action Suggestions (Dismissible) */}
          {showSuggestionsBar && (
          <div className="px-3.5 pt-2.5 pb-2 border-t border-[#F0EEE8] dark:border-[#1E2430] space-y-2 bg-[#FAF9F7] dark:bg-[#10141C]">
            <div className="flex items-center justify-between text-[10.5px] text-[#8D93A0]">
              <span>Context-aware suggestions</span>
              <button
                type="button"
                onClick={() =>
                  updateDismissedSuggestions((prev) => ({ ...prev, hidden: true }))
                }
                title="Dismiss suggestions"
                className="inline-flex items-center gap-0.5 hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
              >
                <X className="w-3 h-3" />
                <span>Dismiss</span>
              </button>
            </div>
            {visibleAgentSuggestions[0] && (
              <div className="flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040]">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 text-[11px] font-medium text-[#14171F] dark:text-[#F1F4F9]">
                    <Sparkles className="w-3 h-3 text-[#E05A47] shrink-0" />
                    <span className="truncate">
                      Suggest: {visibleAgentSuggestions[0].personaName}
                    </span>
                    <span className="text-[#8D93A0] font-mono text-[10px] shrink-0">
                      · {visibleAgentSuggestions[0].cliRuntime}
                    </span>
                  </div>
                  <div className="text-[10.5px] text-[#5B6270] dark:text-[#94A0B8] truncate pl-4.5">
                    {visibleAgentSuggestions[0].reason}
                  </div>
                </div>
                <div className="flex items-center gap-1 shrink-0">
                  <button
                    type="button"
                    disabled={orchestratorThinking}
                    onClick={() =>
                      onSendOrchestrator(visibleAgentSuggestions[0].chatCommand)
                    }
                    className="inline-flex items-center gap-1 px-2 py-1 rounded-md bg-[#14171F] dark:bg-[#F1F4F9] text-white dark:text-[#0F1218] text-[11px] font-medium hover:opacity-90 disabled:opacity-40 whitespace-nowrap cursor-pointer"
                  >
                    <UserPlus className="w-3 h-3" />
                    Add
                  </button>
                  <button
                    type="button"
                    aria-label="Dismiss agent suggestion"
                    onClick={() => {
                      const id = visibleAgentSuggestions[0].id;
                      updateDismissedSuggestions((prev) => ({
                        ...prev,
                        agentIds: prev.agentIds.includes(id) ? prev.agentIds : [...prev.agentIds, id],
                      }));
                    }}
                    className="p-1 rounded-md text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] cursor-pointer"
                  >
                    <X className="w-3 h-3" />
                  </button>
                </div>
              </div>
            )}

            {visibleActionSuggestions.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {visibleActionSuggestions.map((act) => (
                  <div
                    key={act.id}
                    className={`inline-flex items-center rounded-md text-[11px] font-medium transition-colors ${
                      act.kind === 'disband'
                        ? 'bg-[#FEF2F2] dark:bg-[#2A161A] text-[#B91C1C] dark:text-[#FCA5A5]'
                        : act.kind === 'unblock'
                          ? 'bg-[#FFFBEB] dark:bg-[#261E11] text-[#B45309] dark:text-[#FCD34D]'
                          : 'bg-white dark:bg-[#1B202C] border border-[#E5E2D9] dark:border-[#283040] text-[#374151] dark:text-[#CBD5E1]'
                    }`}
                  >
                    <button
                      type="button"
                      onClick={() =>
                        onSendOrchestrator(act.prompt, {
                          goalId: goalFilterId !== 'all' ? goalFilterId : undefined,
                        })
                      }
                      disabled={orchestratorThinking}
                      className="pl-2.5 pr-1.5 py-1 hover:underline cursor-pointer disabled:opacity-40"
                    >
                      {act.label}
                    </button>
                    <button
                      type="button"
                      aria-label={`Dismiss ${act.label}`}
                      onClick={() =>
                        updateDismissedSuggestions((prev) => ({
                          ...prev,
                          actionIds: prev.actionIds.includes(act.id)
                            ? prev.actionIds
                            : [...prev.actionIds, act.id],
                        }))
                      }
                      className="pr-1.5 pl-0.5 py-1 opacity-60 hover:opacity-100 cursor-pointer"
                    >
                      <X className="w-2.5 h-2.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
          )}

          {/* Orchestrator Chat Composer with @entity & @device>/path Autocomplete */}
          <form onSubmit={handleChatSubmit} className="relative p-3 bg-white dark:bg-[#141821] space-y-1.5">
            {activeMention && (
              <div
                role="listbox"
                aria-label="Mention workspace entity or device"
                className="absolute left-3 right-3 bottom-full mb-1.5 z-40 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] shadow-xl overflow-hidden"
              >
                {activeMention.stage === 'mention' ? (
                  <>
                    <div className="px-3 py-1.5 border-b border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F6] dark:bg-[#11151E] flex items-center justify-between gap-2 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8]">
                      <span className="truncate">
                        Mention <code className="font-mono">@g:</code> <code className="font-mono">@t:</code> <code className="font-mono">@n:</code> <code className="font-mono">@o:</code> <code className="font-mono">@a:</code> or <code className="font-mono">@device&gt;</code>
                      </span>
                      <span className="font-mono text-[10px] opacity-75 shrink-0">↑↓ · Enter</span>
                    </div>
                    {mentionOptions.length === 0 ? (
                      <div className="px-3 py-3 text-xs text-[#8D93A0]">
                        No items in this workspace match &ldquo;@{activeMention.query}&rdquo;.
                      </div>
                    ) : (
                      <div ref={mentionListRef} className="max-h-56 overflow-y-auto py-1">
                        {mentionOptions.map((item, idx) => {
                          const selected = idx === mentionIndex;
                          if (item.kind === 'entity') {
                            const { entity } = item;
                            return (
                              <button
                                key={item.key}
                                type="button"
                                role="option"
                                aria-selected={selected}
                                onMouseDown={(e) => {
                                  e.preventDefault();
                                  handleSelectMentionSuggestion(item);
                                }}
                                onMouseEnter={() => setMentionIndex(idx)}
                                className={`w-full px-3 py-1.5 text-left flex items-center justify-between gap-2 text-xs cursor-pointer ${
                                  selected
                                    ? 'bg-[#E05A47]/12 text-[#14171F] dark:text-[#F1F4F9]'
                                    : 'text-[#2D3340] dark:text-[#CBD5E1] hover:bg-[#F7F6F3] dark:hover:bg-[#1E2430]'
                                }`}
                              >
                                <div className="flex items-center gap-2 min-w-0 flex-1">
                                  {renderMentionKindIcon(entity.prefix)}
                                  <span className="px-1.5 py-0.5 rounded bg-[#F2F0EB] dark:bg-[#232A38] font-mono text-[10.5px] font-medium text-[#14171F] dark:text-[#F1F4F9] shrink-0">
                                    {entity.tag}
                                  </span>
                                  <div className="min-w-0 flex-1">
                                    <div className="font-medium truncate">{entity.title}</div>
                                    <div className="text-[10px] text-[#8D93A0] truncate">
                                      {entity.subtitle}
                                    </div>
                                  </div>
                                </div>
                              </button>
                            );
                          }

                          const { device: dev, handle } = item;
                          const isOnline = dev.status !== 'offline';
                          return (
                            <button
                              key={item.key}
                              type="button"
                              role="option"
                              aria-selected={selected}
                              onMouseDown={(e) => {
                                e.preventDefault();
                                handleSelectMentionSuggestion(item);
                              }}
                              onMouseEnter={() => setMentionIndex(idx)}
                              className={`w-full px-3 py-1.5 text-left flex items-center justify-between gap-2 text-xs cursor-pointer ${
                                selected
                                  ? 'bg-[#E05A47]/12 text-[#14171F] dark:text-[#F1F4F9]'
                                  : 'text-[#2D3340] dark:text-[#CBD5E1] hover:bg-[#F7F6F3] dark:hover:bg-[#1E2430]'
                              }`}
                            >
                              <div className="flex items-center gap-2 min-w-0">
                                <Laptop className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />
                                <span className="font-mono font-medium truncate">
                                  @{handle}&gt;
                                </span>
                                <span className="text-[10.5px] text-[#8D93A0] truncate">
                                  {dev.os} · {dev.directories.length} folder{dev.directories.length === 1 ? '' : 's'}
                                </span>
                              </div>
                              <span
                                className={`inline-flex items-center gap-1 text-[10px] shrink-0 ${
                                  isOnline
                                    ? 'text-[#16A34A] dark:text-[#4ADE80]'
                                    : 'text-[#DC2626] dark:text-[#FCA5A5]'
                                }`}
                              >
                                <span
                                  className={`w-1.5 h-1.5 rounded-full ${
                                    isOnline ? 'bg-[#16A34A]' : 'bg-[#DC2626]'
                                  }`}
                                />
                                {isOnline ? 'Online' : 'Offline'}
                              </span>
                            </button>
                          );
                        })}
                      </div>
                    )}
                  </>
                ) : (
                  <>
                    <div className="px-3 py-1.5 border-b border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F6] dark:bg-[#11151E] flex items-center justify-between gap-2 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8]">
                      <div className="flex items-center gap-1.5 min-w-0 truncate">
                        <Laptop className="w-3 h-3 text-[#E05A47] shrink-0" />
                        <span className="font-mono font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">
                          {matchedMentionDevice?.name ?? activeMention.deviceHandle}
                        </span>
                        {mentionLoading && <Loader2 className="w-3 h-3 animate-spin text-[#E05A47] shrink-0" />}
                        {!mentionLoading && mentionFallback && (
                          <span className="text-[10px] text-[#D97706] dark:text-[#FBBF24] shrink-0">
                            {mentionDeviceOnline ? 'shared folders' : 'offline · shared folders'}
                          </span>
                        )}
                      </div>
                      {activeMention.pathQuery && activeMention.pathQuery.endsWith('/') && (
                        <button
                          type="button"
                          onMouseDown={(e) => {
                            e.preventDefault();
                            const handle = matchedMentionDevice
                              ? getDeviceHandle(matchedMentionDevice)
                              : activeMention.deviceHandle;
                            replaceActiveMention(`@${handle}>${activeMention.pathQuery} `);
                          }}
                          className="text-[10px] font-medium text-[#E05A47] hover:underline shrink-0 cursor-pointer"
                        >
                          Use folder
                        </button>
                      )}
                    </div>

                    {!matchedMentionDevice ? (
                      <div className="px-3 py-3 text-xs text-[#8D93A0]">
                        Device <code className="font-mono">{activeMention.deviceHandle}</code> not found. Type <code className="font-mono">@</code> to pick a paired device.
                      </div>
                    ) : !mentionLoading && mentionFiles.length === 0 ? (
                      <div className="px-3 py-3 text-xs text-[#8D93A0] space-y-1">
                        {matchedMentionDevice.directories.length === 0 ? (
                          <>
                            <div>No shared folders on {matchedMentionDevice.name} yet.</div>
                            <div className="font-mono text-[10.5px] text-[#5B6270] dark:text-[#94A0B8]">
                              Run: teefd share &lt;path&gt;
                            </div>
                          </>
                        ) : (
                          <div>No files or folders match &ldquo;{activeMention.pathQuery}&rdquo;.</div>
                        )}
                      </div>
                    ) : (
                      <div className="max-h-56 overflow-y-auto py-1">
                        {mentionFiles.map((entry, idx) => {
                          const selected = idx === mentionIndex;
                          return (
                            <div
                              key={entry.path}
                              onMouseEnter={() => setMentionIndex(idx)}
                              className={`px-3 py-1.5 flex items-center justify-between gap-2 text-xs ${
                                selected
                                  ? 'bg-[#E05A47]/12 text-[#14171F] dark:text-[#F1F4F9]'
                                  : 'text-[#2D3340] dark:text-[#CBD5E1] hover:bg-[#F7F6F3] dark:hover:bg-[#1E2430]'
                              }`}
                            >
                              <button
                                type="button"
                                onMouseDown={(e) => {
                                  e.preventDefault();
                                  handleSelectMentionEntry(entry, false);
                                }}
                                className="flex-1 min-w-0 flex items-center gap-2 text-left cursor-pointer"
                              >
                                {entry.isDir ? (
                                  <Folder className="w-3.5 h-3.5 text-[#D97706] shrink-0" />
                                ) : (
                                  <FileText className="w-3.5 h-3.5 text-[#2563EB] dark:text-[#60A5FA] shrink-0" />
                                )}
                                <div className="min-w-0 flex-1">
                                  <div className="font-mono text-[11.5px] font-medium truncate">
                                    {entry.name}
                                    {entry.isDir ? '/' : ''}
                                  </div>
                                  <div className="font-mono text-[10px] text-[#8D93A0] truncate">
                                    {entry.path}
                                  </div>
                                </div>
                              </button>
                              {entry.isDir && (
                                <button
                                  type="button"
                                  title="Mention this folder directly"
                                  onMouseDown={(e) => {
                                    e.preventDefault();
                                    handleSelectMentionEntry(entry, true);
                                  }}
                                  className="px-1.5 py-0.5 rounded border border-[#E5E2D9] dark:border-[#283040] text-[10px] text-[#5B6270] dark:text-[#94A0B8] hover:border-[#E05A47] hover:text-[#E05A47] shrink-0 cursor-pointer"
                                >
                                  Mention
                                </button>
                              )}
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </>
                )}
              </div>
            )}

            <AttachmentChips items={attachments.items} onRemove={attachments.remove} />
            <div
              {...attachments.dropProps}
              className="rounded-xl border border-[#E5E2D9] dark:border-[#283040] bg-[#F7F6F3] dark:bg-[#0F1218] focus-within:border-[#E05A47] p-2 flex items-end gap-2"
            >
              {attachmentsEnabled && <AttachButton onFiles={attachments.addFiles} />}
              <textarea
                ref={chatInputRef}
                onPaste={attachments.onPaste}
                rows={2}
                value={chatInput}
                onChange={(e) => {
                  setChatInput(e.target.value);
                  setChatCursor(e.target.selectionStart ?? e.target.value.length);
                  setMentionDismissedToken(null);
                }}
                onClick={(e) => setChatCursor(e.currentTarget.selectionStart ?? chatInput.length)}
                onKeyUp={(e) => setChatCursor(e.currentTarget.selectionStart ?? chatInput.length)}
                onKeyDown={(e) => {
                  if (activeMention) {
                    const count =
                      activeMention.stage === 'mention'
                        ? mentionOptions.length
                        : mentionFiles.length;
                    if (e.key === 'Escape') {
                      e.preventDefault();
                      setMentionDismissedToken(chatInput.slice(activeMention.start, activeMention.end));
                      return;
                    }
                    if (count > 0 && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
                      e.preventDefault();
                      setMentionIndex((prev) =>
                        e.key === 'ArrowDown' ? (prev + 1) % count : (prev - 1 + count) % count
                      );
                      return;
                    }
                    if (count > 0 && (e.key === 'Enter' || e.key === 'Tab')) {
                      e.preventDefault();
                      if (activeMention.stage === 'mention') {
                        const item = mentionOptions[mentionIndex] ?? mentionOptions[0];
                        if (item) handleSelectMentionSuggestion(item);
                      } else {
                        const entry = mentionFiles[mentionIndex] ?? mentionFiles[0];
                        if (entry) handleSelectMentionEntry(entry, false);
                      }
                      return;
                    }
                  }
                  if (e.key === 'Enter' && !e.shiftKey) {
                    e.preventDefault();
                    handleChatSubmit();
                  }
                }}
                placeholder="Type @ to mention @g:/@t:/@n:/@o:/@a: or @device>/path, ask a question, or steer pods..."
                className="flex-1 resize-none bg-transparent text-xs leading-relaxed text-[#14171F] dark:text-[#F1F4F9] outline-none placeholder:text-[#8D93A0]"
              />
              <button
                type="submit"
                disabled={
                  (!chatInput.trim() && attachments.ids.length === 0) ||
                  orchestratorThinking ||
                  attachments.uploading
                }
                aria-label="Send to Orchestrator"
                className="w-8 h-8 rounded-lg bg-[#E05A47] hover:bg-[#C94937] disabled:opacity-40 text-white inline-flex items-center justify-center shrink-0 transition-colors cursor-pointer"
              >
                <Send className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="flex items-center justify-between gap-2 text-[11px] text-[#8D93A0] dark:text-[#636F85]">
              <span className="truncate">
                Type <code className="font-mono">@</code> to reference workspace items or <code className="font-mono">@device&gt;/path</code>.
              </span>
              {hasAnyRawSuggestions && !showSuggestionsBar && hasDismissedAny && (
                <button
                  type="button"
                  onClick={() => updateDismissedSuggestions(() => EMPTY_DISMISSED)}
                  className="text-[10.5px] text-[#E05A47] hover:underline whitespace-nowrap shrink-0 cursor-pointer"
                >
                  Show suggestions
                </button>
              )}
            </div>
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
                // Off by default: pinned answers join Shared Team Memory, which every pod run carries.
                const pinChecked = pinFlags[item.id] ?? false;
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
