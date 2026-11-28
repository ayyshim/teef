import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  INITIAL_DEVICES,
  INITIAL_PERSONAS,
  INITIAL_SKILLS,
  INITIAL_TEAMS,
} from '../data/ideCatalog';
import { createBlankBoard, createInitialBoards } from '../data/presets';
import {
  closeGoalOnBoard,
  isNodeInsideFrame,
  nowLabel,
  OrchestratorOptions,
  processOrchestratorMessage,
  reopenArchivedGoalOnBoard,
  stepBoardSimulation,
} from '../engine/simulator';
import { handoffLabel } from '../lib/browser';
import { applyBrowserEvent, browserStore, parseSession } from '../lib/browser/store';
import { createBrowserClient } from '../lib/browser/client';
import { AuthStatus, connectWorkspaceWS, hubApi, WorkspaceSnapshot } from '../lib/api';
import { mergeWorkspaceTeams, teamsForWorkspace } from '../lib/teamScope';
import {
  applyLayoutPositionsToBoard,
  cancelActiveTidyAnimation,
  runResponsiveTidy,
} from '../lib/tidy';
import {
  AgentTeam,
  Board,
  CanvasNode,
  ClientDevice,
  DeviceDirectory,
  DiffNode,
  FrameNode,
  MemoryEntry,
  MemoryNode,
  PersonaProfile,
  Skill,
  StickyColor,
  StickyNode,
  TeamInput,
  ToastMessage,
  ViewportState,
} from '../types/board';

const THEME_KEY = 'teef-theme-v1';
const VIEWPORT_KEY_PREFIX = 'teef-vp-v1:';
const MAX_HISTORY = 30;

function loadSavedViewport(boardId: string): ViewportState | null {
  try {
    const raw = localStorage.getItem(VIEWPORT_KEY_PREFIX + boardId);
    if (!raw) return null;
    const vp = JSON.parse(raw) as Partial<ViewportState>;
    if (
      typeof vp.x === 'number' &&
      Number.isFinite(vp.x) &&
      typeof vp.y === 'number' &&
      Number.isFinite(vp.y) &&
      typeof vp.zoom === 'number' &&
      Number.isFinite(vp.zoom) &&
      vp.zoom > 0
    ) {
      return { x: vp.x, y: vp.y, zoom: vp.zoom };
    }
  } catch {
    // ignore storage errors
  }
  return null;
}

function saveViewport(boardId: string, vp: ViewportState) {
  try {
    localStorage.setItem(VIEWPORT_KEY_PREFIX + boardId, JSON.stringify(vp));
  } catch {
    // ignore storage errors
  }
}

function uid(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}-${Date.now().toString(36).slice(-4)}`;
}

function normalizeTeam(t: AgentTeam): AgentTeam {
  return {
    ...t,
    members: Array.isArray(t.members)
      ? t.members.map((m) => ({ ...m, skillIds: Array.isArray(m.skillIds) ? m.skillIds : [] }))
      : [],
    guardrails: Array.isArray(t.guardrails) ? t.guardrails : [],
    allowedWorkspaceIds: Array.isArray(t.allowedWorkspaceIds) ? t.allowedWorkspaceIds : [],
  };
}

function normalizeNode(n: CanvasNode): CanvasNode {
  if (n.type === 'goal') {
    return { ...n, spawnedTaskIds: Array.isArray(n.spawnedTaskIds) ? n.spawnedTaskIds : [] };
  }
  if (n.type === 'agent') {
    return {
      ...n,
      steps: Array.isArray(n.steps) ? n.steps : [],
      logs: Array.isArray(n.logs) ? n.logs : [],
      terminalLines: Array.isArray(n.terminalLines) ? n.terminalLines : [],
      equippedSkillIds: Array.isArray(n.equippedSkillIds) ? n.equippedSkillIds : [],
    };
  }
  if (n.type === 'diff') {
    return {
      ...n,
      lines: Array.isArray(n.lines) ? n.lines : [],
      comments: Array.isArray(n.comments) ? n.comments : [],
    };
  }
  if (n.type === 'memory') {
    return { ...n, entries: Array.isArray(n.entries) ? n.entries : [] };
  }
  return n;
}

function stripBoardToSummary(b: Board): Board {
  return {
    ...b,
    nodes: [],
    edges: [],
    inboxItems: [],
    activities: [],
    chatMessages: [],
    attachments: [],
    archivedGoals: [],
    orchestratorThinking: false,
    orchestratorThinkingSteps: [],
  };
}

function normalizeBoard(b: Board): Board {
  return {
    ...b,
    mountedDirectories: Array.isArray(b.mountedDirectories) ? b.mountedDirectories : [],
    viewport: b.viewport && typeof b.viewport.zoom === 'number' && b.viewport.zoom > 0
      ? b.viewport
      : { x: 46, y: 38, zoom: 0.82 },
    nodes: Array.isArray(b.nodes) ? b.nodes.map(normalizeNode) : [],
    edges: Array.isArray(b.edges) ? b.edges : [],
    inboxItems: Array.isArray(b.inboxItems) ? b.inboxItems : [],
    activities: Array.isArray(b.activities) ? b.activities : [],
    chatMessages: Array.isArray(b.chatMessages) ? b.chatMessages : [],
    attachments: Array.isArray(b.attachments) ? b.attachments : [],
    archivedGoals: Array.isArray(b.archivedGoals)
      ? b.archivedGoals.map((a) => ({
          ...a,
          goal: normalizeNode(a.goal) as typeof a.goal,
          tasks: Array.isArray(a.tasks) ? a.tasks.map((t) => normalizeNode(t) as typeof t) : [],
          outputs: Array.isArray(a.outputs) ? a.outputs.map((o) => normalizeNode(o) as typeof o) : [],
          attachments: Array.isArray(a.attachments) ? a.attachments : [],
          edges: Array.isArray(a.edges) ? a.edges : [],
          frames: Array.isArray(a.frames) ? a.frames : [],
          activities: Array.isArray(a.activities) ? a.activities : [],
          messages: Array.isArray(a.messages) ? a.messages : [],
        }))
      : [],
  };
}

export function useBoardStore() {
  const initialBoards = useMemo(() => createInitialBoards(), []);
  const [boards, setBoards] = useState<Board[]>(initialBoards);
  const [activeBoardId, setActiveBoardId] = useState<string>(initialBoards[0].id);
  const [skills, setSkills] = useState<Skill[]>(INITIAL_SKILLS);
  const [personas, setPersonas] = useState<PersonaProfile[]>(INITIAL_PERSONAS);
  const [teams, setTeams] = useState<AgentTeam[]>(INITIAL_TEAMS);
  const [devices, setDevices] = useState<ClientDevice[]>(INITIAL_DEVICES);
  const [localThinkingByBoard, setLocalThinkingByBoard] = useState<Record<string, number>>({});

  const [hubConnected, setHubConnected] = useState(false);
  const [authLoading, setAuthLoading] = useState(true);
  const [authStatus, setAuthStatus] = useState<AuthStatus>({
    authRequired: false,
    authenticated: true,
    totpRequired: false,
    smtpEnabled: false,
  });

  const [history, setHistory] = useState<{ past: Board[]; future: Board[] }>({
    past: [],
    future: [],
  });
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [theme, setTheme] = useState<'light' | 'dark'>(() => {
    try {
      const saved = localStorage.getItem(THEME_KEY);
      if (saved === 'dark' || saved === 'light') return saved;
    } catch {
      // ignore
    }
    return 'light';
  });

  const activeBoard = useMemo(
    () => boards.find((b) => b.id === activeBoardId) ?? boards[0],
    [boards, activeBoardId]
  );

  const orchestratorThinking =
    (localThinkingByBoard[activeBoard?.id ?? ''] ?? 0) > 0 ||
    Boolean(activeBoard?.orchestratorThinking);
  const orchestratorThinkingSteps = activeBoard?.orchestratorThinkingSteps ?? [];

  const workspaceTeams = useMemo(
    () => (activeBoard ? teamsForWorkspace(teams, activeBoard.id) : []),
    [teams, activeBoard?.id]
  );

  const activeTeam = useMemo(
    () =>
      activeBoard?.activeTeamId
        ? workspaceTeams.find((t) => t.id === activeBoard.activeTeamId)
        : undefined,
    [workspaceTeams, activeBoard?.activeTeamId]
  );

  const activeBoardIdRef = useRef<string>(activeBoardId);
  activeBoardIdRef.current = activeBoardId;
  const workspaceSwitchSeqRef = useRef(0);
  const dragSnapshotRef = useRef<Board | null>(null);
  const inFlightLayoutBoardIdRef = useRef<string | null>(null);
  const layoutCommitSeqRef = useRef(0);
  const pendingNodeEditsRef = useRef<Map<string, { boardId: string; seq: number; node: CanvasNode }>>(
    new Map()
  );
  const nodeEditSeqRef = useRef(0);
  const viewportSaveTimerRef = useRef<number | null>(null);
  const hasLoadedHubRef = useRef(false);

  const resetWorkspaceTransientState = useCallback(() => {
    workspaceSwitchSeqRef.current += 1;
    dragSnapshotRef.current = null;
    inFlightLayoutBoardIdRef.current = null;
    layoutCommitSeqRef.current += 1;
    pendingNodeEditsRef.current.clear();
    nodeEditSeqRef.current += 1;
    if (viewportSaveTimerRef.current !== null) {
      window.clearTimeout(viewportSaveTimerRef.current);
      viewportSaveTimerRef.current = null;
    }
    cancelActiveTidyAnimation();
    setHistory({ past: [], future: [] });
  }, []);

  const switchToBoard = useCallback(
    (boardId: string) => {
      resetWorkspaceTransientState();
      activeBoardIdRef.current = boardId;
      setActiveBoardId(boardId);
    },
    [resetWorkspaceTransientState]
  );

  const adjustLocalThinking = useCallback((boardId: string, delta: 1 | -1) => {
    setLocalThinkingByBoard((prev) => {
      const nextCount = Math.max(0, (prev[boardId] ?? 0) + delta);
      if (nextCount === 0) {
        if (!(boardId in prev)) return prev;
        const copy = { ...prev };
        delete copy[boardId];
        return copy;
      }
      return { ...prev, [boardId]: nextCount };
    });
  }, []);

  const mergeServerBoard = useCallback((incoming: Board, prev?: Board): Board => {
    const clean = normalizeBoard(incoming);
    // Preserve local camera viewport so heartbeats, WS updates, and node drops never snap the canvas back to center.
    let viewport = clean.viewport;
    if (prev && hasLoadedHubRef.current) {
      viewport = prev.viewport;
    } else {
      const saved = loadSavedViewport(clean.id);
      if (saved) viewport = saved;
    }

    // While dragging/resizing or saving a node layout batch, preserve live local node geometry.
    const lockLayout =
      (dragSnapshotRef.current && prev?.id === dragSnapshotRef.current.id) ||
      (inFlightLayoutBoardIdRef.current && prev?.id === inFlightLayoutBoardIdRef.current);
    const hasPendingEdits = Array.from(pendingNodeEditsRef.current.values()).some(
      (entry) => entry.boardId === clean.id
    );
    if ((prev && lockLayout) || hasPendingEdits) {
      const prevGeom = prev && lockLayout ? new Map(prev.nodes.map((n) => [n.id, n])) : null;
      return {
        ...clean,
        viewport,
        nodes: clean.nodes.map((n) => {
          let merged = n;
          const pending = pendingNodeEditsRef.current.get(n.id);
          if (pending && pending.boardId === clean.id) {
            merged = pending.node;
          }
          const local = prevGeom?.get(n.id);
          if (local) {
            merged = { ...merged, x: local.x, y: local.y, width: local.width, height: local.height };
          }
          return merged;
        }),
      };
    }

    return { ...clean, viewport };
  }, []);

  const applySnapshot = useCallback(
    (snap: WorkspaceSnapshot, resetViewports = false) => {
      if (Array.isArray(snap.boards) && snap.boards.length > 0) {
        setBoards((prevBoards) => {
          const prevById = new Map(prevBoards.map((b) => [b.id, b]));
          return snap.boards.map((b) =>
            resetViewports ? normalizeBoard(b) : mergeServerBoard(b, prevById.get(b.id))
          );
        });
        hasLoadedHubRef.current = true;
        setActiveBoardId((cur) => {
          const current = snap.boards.find((b) => b.id === cur);
          if (current && !current.archived) return cur;
          const firstActive = snap.boards.find((b) => !b.archived);
          return firstActive ? firstActive.id : snap.boards[0].id;
        });
      }
      if (Array.isArray(snap.teams)) {
        setTeams(snap.teams.map(normalizeTeam));
      }
      if (Array.isArray(snap.personas)) {
        setPersonas(
          snap.personas.map((p) => ({
            ...p,
            recommendedSkillIds: Array.isArray(p.recommendedSkillIds) ? p.recommendedSkillIds : [],
          }))
        );
      }
      if (Array.isArray(snap.skills)) {
        setSkills(
          snap.skills.map((s) => ({
            ...s,
            triggers: Array.isArray(s.triggers) ? s.triggers : [],
            checklistSteps: Array.isArray(s.checklistSteps) ? s.checklistSteps : [],
            allowedTools: Array.isArray(s.allowedTools) ? s.allowedTools : [],
          }))
        );
      }
      if (Array.isArray(snap.devices)) {
        setDevices(
          snap.devices.map((d) => ({
            ...d,
            installedClis: Array.isArray(d.installedClis) ? d.installedClis : [],
            installedModels:
              d.installedModels && typeof d.installedModels === 'object'
                ? d.installedModels
                : undefined,
            directories: Array.isArray(d.directories) ? d.directories : [],
          }))
        );
      }
    },
    [mergeServerBoard]
  );

  const replaceBoard = useCallback(
    (nextBoard: Board) => {
      setBoards((prev) =>
        prev.map((b) => (b.id === nextBoard.id ? mergeServerBoard(nextBoard, b) : b))
      );
    },
    [mergeServerBoard]
  );

  const refreshAuthAndState = useCallback(async () => {
    try {
      const me = await hubApi.authMe();
      setAuthStatus(me);
      setHubConnected(true);
      if (!me.authRequired || me.authenticated) {
        const snap = await hubApi.getState();
        applySnapshot(snap);
      }
    } catch {
      // Hub unavailable — stay in local preview mode
      setHubConnected(false);
    } finally {
      setAuthLoading(false);
    }
  }, [applySnapshot]);

  useEffect(() => {
    void refreshAuthAndState();
  }, [refreshAuthAndState]);

  const pushToast = useCallback(
    (title: string, detail?: string, tone: ToastMessage['tone'] = 'default', ttlMs = 3400) => {
      const id = uid('toast');
      setToasts((prev) => [...prev.slice(-3), { id, title, detail, tone }]);
      window.setTimeout(() => {
        setToasts((prev) => prev.filter((t) => t.id !== id));
      }, ttlMs);
    },
    []
  );

  // Live WebSocket subscription to the Go Hub for the active workspace
  const canConnectWS = hubConnected && (!authStatus.authRequired || authStatus.authenticated);
  useEffect(() => {
    if (!canConnectWS || !activeBoardId) return;
    const subscribedBoardId = activeBoardId;
    browserStore.reset();
    // Sessions that started before this socket connected.
    void createBrowserClient(subscribedBoardId)
      .list()
      .then((list) => {
        if (activeBoardIdRef.current !== subscribedBoardId) return;
        list.forEach((raw) => {
          const s = parseSession(raw);
          if (s) browserStore.upsertSession(s);
        });
      })
      .catch(() => undefined);
    return connectWorkspaceWS(subscribedBoardId, (ev) => {
      if (activeBoardIdRef.current !== subscribedBoardId) return;
      if (ev.workspaceId && ev.workspaceId !== subscribedBoardId) return;
      if (ev.type === 'BROWSER_SESSION' || ev.type === 'BROWSER_FRAME') {
        const wall = applyBrowserEvent(ev.type, ev.payload);
        if (wall) {
          pushToast(
            'Browser needs you',
            wall.reason || `Auth wall on ${wall.url || 'a page'} — take over to continue`,
            'warning'
          );
        }
        return;
      }
      if (ev.type === 'SNAPSHOT' || ev.type === 'DEVICE_STATUS') {
        applySnapshot(ev.payload as WorkspaceSnapshot);
        return;
      }
      if (ev.type === 'TERMINAL_LINE' || ev.type === 'ATTACHMENT_ADDED') {
        const p = ev.payload as { board?: Board };
        if (p?.board && p.board.id === subscribedBoardId) {
          replaceBoard(p.board);
        }
        return;
      }
      const maybeBoard = ev.payload as Board | undefined;
      if (
        maybeBoard &&
        typeof maybeBoard.id === 'string' &&
        maybeBoard.id === subscribedBoardId &&
        Array.isArray(maybeBoard.nodes)
      ) {
        replaceBoard(maybeBoard);
      }
    });
  }, [canConnectWS, activeBoardId, applySnapshot, replaceBoard, pushToast]);

  useEffect(() => {
    const root = document.documentElement;
    if (theme === 'dark') root.classList.add('dark');
    else root.classList.remove('dark');
    try {
      localStorage.setItem(THEME_KEY, theme);
    } catch {
      // ignore
    }
  }, [theme]);

  const dismissToast = useCallback((id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const toggleTheme = useCallback(() => {
    setTheme((t) => (t === 'light' ? 'dark' : 'light'));
  }, []);

  const updateActiveBoard = useCallback(
    (updater: (board: Board) => Board, recordHistory = true) => {
      setBoards((prevBoards) => {
        const current = prevBoards.find((b) => b.id === activeBoardId) ?? prevBoards[0];
        if (!current) return prevBoards;
        const next = updater(current);
        if (next === current) return prevBoards;

        if (recordHistory) {
          setHistory((h) => ({
            past: [...h.past.slice(-(MAX_HISTORY - 1)), current],
            future: [],
          }));
        }

        return prevBoards.map((b) => (b.id === current.id ? next : b));
      });
    },
    [activeBoardId]
  );

  // Local fallback simulation heartbeat only when Hub is NOT connected
  const simRunning = activeBoard?.simulationRunning ?? false;
  useEffect(() => {
    if (hubConnected || !simRunning) return;
    const timer = window.setInterval(() => {
      updateActiveBoard((b) => stepBoardSimulation(b), false);
    }, 3000);
    return () => window.clearInterval(timer);
  }, [hubConnected, simRunning, updateActiveBoard]);

  // Undo / Redo (synced back to Hub)
  const undo = useCallback(() => {
    setHistory((h) => {
      if (h.past.length === 0) return h;
      const previous = h.past[h.past.length - 1];
      if (previous.id !== activeBoardId) return { past: [], future: [] };
      const nextPast = h.past.slice(0, -1);
      setBoards((prevBoards) =>
        prevBoards.map((b) => (b.id === activeBoardId ? previous : b))
      );
      if (hubConnected) {
        void hubApi.patchWorkspace(activeBoardId, { board: previous });
      }
      return {
        past: nextPast,
        future: activeBoard ? [activeBoard, ...h.future.slice(0, MAX_HISTORY - 1)] : h.future,
      };
    });
  }, [activeBoard, activeBoardId, hubConnected]);

  const redo = useCallback(() => {
    setHistory((h) => {
      if (h.future.length === 0) return h;
      const nextBoard = h.future[0];
      if (nextBoard.id !== activeBoardId) return { past: [], future: [] };
      const remaining = h.future.slice(1);
      setBoards((prevBoards) =>
        prevBoards.map((b) => (b.id === activeBoardId ? nextBoard : b))
      );
      if (hubConnected) {
        void hubApi.patchWorkspace(activeBoardId, { board: nextBoard });
      }
      return {
        past: activeBoard ? [...h.past.slice(-(MAX_HISTORY - 1)), activeBoard] : h.past,
        future: remaining,
      };
    });
  }, [activeBoard, activeBoardId, hubConnected]);

  const setViewport = useCallback(
    (updater: ViewportState | ((v: ViewportState) => ViewportState)) => {
      updateActiveBoard((board) => {
        const nextVp = typeof updater === 'function' ? updater(board.viewport) : updater;
        if (viewportSaveTimerRef.current !== null) {
          window.clearTimeout(viewportSaveTimerRef.current);
        }
        const boardId = board.id;
        viewportSaveTimerRef.current = window.setTimeout(() => {
          saveViewport(boardId, nextVp);
          viewportSaveTimerRef.current = null;
        }, 180);
        return { ...board, viewport: nextVp };
      }, false);
    },
    [updateActiveBoard]
  );

  const selectBoard = useCallback(
    (boardId: string) => {
      if (hubConnected) {
        // Scrub prior workspace data from memory immediately so nothing from the old workspace can render or leak.
        // The target board also restarts from its saved camera so the previous workspace's pan/zoom never carries over.
        setBoards((prev) =>
          prev.map((b) => {
            if (b.id !== boardId) return stripBoardToSummary(b);
            const saved = loadSavedViewport(b.id);
            return saved ? { ...b, viewport: saved } : b;
          })
        );
        setTeams((prev) => teamsForWorkspace(prev, boardId));
      }
      switchToBoard(boardId);
      const switchSeq = workspaceSwitchSeqRef.current;
      if (hubConnected) {
        void hubApi
          .getState(boardId)
          .then((snap) => {
            if (
              workspaceSwitchSeqRef.current !== switchSeq ||
              activeBoardIdRef.current !== boardId
            ) {
              return;
            }
            applySnapshot(snap);
          })
          .catch(() => {
            // ignore transient fetch errors; the workspace socket sends a scoped snapshot on connect
          });
      }
    },
    [applySnapshot, hubConnected, switchToBoard]
  );

  const createNewBoard = useCallback(
    (name: string) => {
      const clean = name.trim() || 'Untitled Workspace';
      if (hubConnected) {
        void hubApi
          .createWorkspace(clean, activeTeam?.id)
          .then(async (fresh) => {
            const scoped = await hubApi.listWorkspaceTeams(fresh.id).catch(() => null);
            if (Array.isArray(scoped)) {
              setTeams((prev) => mergeWorkspaceTeams(prev, fresh.id, scoped.map(normalizeTeam)));
            }
            setBoards((prev) =>
              prev.some((b) => b.id === fresh.id) ? prev : [...prev, normalizeBoard(fresh)]
            );
            switchToBoard(fresh.id);
            pushToast('Created new workspace', fresh.name, 'success');
          })
          .catch((err) => {
            pushToast(
              'Could not create workspace',
              err instanceof Error ? err.message : 'Request failed',
              'warning'
            );
          });
        return;
      }
      const fresh = createBlankBoard(clean, '');
      if (activeTeam) {
        const clonedTeam: AgentTeam = {
          ...activeTeam,
          id: uid('team'),
          allowedWorkspaceIds: [fresh.id],
          members: activeTeam.members.map((m) => ({
            ...m,
            id: uid('mem'),
            skillIds: [...m.skillIds],
          })),
          guardrails: [...activeTeam.guardrails],
        };
        fresh.activeTeamId = clonedTeam.id;
        setTeams((prev) => [...prev, clonedTeam]);
      }
      setBoards((prev) => [...prev, fresh]);
      switchToBoard(fresh.id);
      pushToast('Created new workspace', fresh.name, 'success');
    },
    [activeTeam, hubConnected, pushToast, switchToBoard]
  );

  const resetPresets = useCallback(() => {
    if (hubConnected) {
      // Outside sim mode the button reads "Reset workspace", so only the active workspace is reset.
      const scopedId = authStatus.simMode ? undefined : activeBoardIdRef.current;
      void hubApi.resetPresets(scopedId).then((snap) => {
        resetWorkspaceTransientState();
        setLocalThinkingByBoard({});
        applySnapshot(snap, true);
        if (scopedId) {
          pushToast('Workspace reset', 'Other workspaces are untouched');
        } else {
          pushToast('Workspaces reset', 'Restored Legal, Film, and Engineering presets & Library');
        }
      });
      return;
    }
    const presets = createInitialBoards();
    setBoards(presets);
    setSkills(INITIAL_SKILLS);
    setPersonas(INITIAL_PERSONAS);
    setTeams(INITIAL_TEAMS);
    setDevices(INITIAL_DEVICES);
    setLocalThinkingByBoard({});
    switchToBoard(presets[0].id);
    pushToast('Workspaces reset', 'Restored Legal, Film, and Engineering presets & Library');
  }, [applySnapshot, authStatus.simMode, hubConnected, pushToast, resetWorkspaceTransientState, switchToBoard]);

  const updateWorkspaceSettings = useCallback(
    (
      workspaceId: string,
      patch: { name?: string; subtitle?: string; logo?: string; archived?: boolean }
    ) => {
      if (hubConnected) {
        void hubApi.patchWorkspace(workspaceId, patch).then((res) => {
          if (res.snapshot) {
            if (patch.archived === true && workspaceId === activeBoardIdRef.current) {
              resetWorkspaceTransientState();
            }
            applySnapshot(res.snapshot);
          } else if (res.board) {
            replaceBoard(res.board);
          }
          if (patch.archived === true) {
            pushToast('Workspace archived', res.board?.name, 'default');
          } else if (patch.archived === false) {
            switchToBoard(workspaceId);
            pushToast('Workspace restored', res.board?.name, 'success');
          } else {
            pushToast('Workspace settings saved', res.board?.name, 'success');
          }
        });
        return;
      }
      setBoards((prev) => {
        const next = prev.map((b) =>
          b.id === workspaceId
            ? {
                ...b,
                ...(patch.name !== undefined ? { name: patch.name } : {}),
                ...(patch.subtitle !== undefined ? { subtitle: patch.subtitle } : {}),
                ...(patch.logo !== undefined ? { logo: patch.logo } : {}),
                ...(patch.archived !== undefined ? { archived: patch.archived } : {}),
                updatedAt: nowLabel(),
              }
            : b
        );
        if (patch.archived === true && !next.some((b) => !b.archived)) {
          const fresh = createBlankBoard('Main Workspace', '');
          next.push(fresh);
          switchToBoard(fresh.id);
        } else if (patch.archived === true && workspaceId === activeBoardId) {
          const fallback = next.find((b) => !b.archived);
          if (fallback) switchToBoard(fallback.id);
        } else if (patch.archived === false) {
          switchToBoard(workspaceId);
        }
        return next;
      });
      pushToast(
        patch.archived === true
          ? 'Workspace archived'
          : patch.archived === false
            ? 'Workspace restored'
            : 'Workspace settings saved',
        undefined,
        patch.archived === true ? 'default' : 'success'
      );
    },
    [activeBoardId, applySnapshot, hubConnected, pushToast, replaceBoard, resetWorkspaceTransientState, switchToBoard]
  );

  // Permanently deletes a workspace and moves to another one. The hub refuses to delete
  // the last workspace; its snapshot broadcast skips the deleted workspace's own socket,
  // so this client drops the board itself and the next workspace's socket refreshes teams.
  const deleteWorkspace = useCallback(
    (workspaceId: string) => {
      const doomed = boards.find((b) => b.id === workspaceId);
      const fallback =
        boards.find((b) => b.id !== workspaceId && !b.archived) ?? boards.find((b) => b.id !== workspaceId);
      if (!fallback) {
        pushToast('Cannot delete workspace', 'Your only workspace cannot be deleted', 'warning');
        return;
      }
      const dropLocally = () => {
        if (workspaceId === activeBoardIdRef.current) switchToBoard(fallback.id);
        setBoards((prev) => prev.filter((b) => b.id !== workspaceId));
        setTeams((prev) =>
          prev.flatMap((t) => {
            if (!t.allowedWorkspaceIds.includes(workspaceId)) return [t];
            const kept = t.allowedWorkspaceIds.filter((id) => id !== workspaceId);
            return kept.length > 0 ? [{ ...t, allowedWorkspaceIds: kept }] : [];
          })
        );
        pushToast('Workspace deleted', doomed?.name, 'default');
      };
      if (!hubConnected) {
        dropLocally();
        return;
      }
      void hubApi
        .deleteWorkspace(workspaceId)
        .then(dropLocally)
        .catch((err) => {
          pushToast(
            'Could not delete workspace',
            err instanceof Error ? err.message : 'Request failed',
            'warning'
          );
        });
    },
    [boards, hubConnected, pushToast, switchToBoard]
  );

  const toggleSimulation = useCallback(() => {
    const nextVal = !activeBoard.simulationRunning;
    updateActiveBoard((b) => ({ ...b, simulationRunning: nextVal }), false);
    if (hubConnected) {
      void hubApi.patchWorkspace(activeBoard.id, { simulationRunning: nextVal });
    }
  }, [activeBoard.id, activeBoard.simulationRunning, hubConnected, updateActiveBoard]);

  // Operator spatial annotations only (Sticky, Frame, Shared Memory)
  const addOperatorNodeAt = useCallback(
    (type: 'sticky' | 'frame' | 'memory', x: number, y: number): string => {
      const tempId = uid(type);
      if (hubConnected) {
        void hubApi.createOperatorNode(activeBoard.id, type, x, y).then(({ board }) => {
          replaceBoard(board);
        });
        return tempId;
      }
      const maxZ = Math.max(
        10,
        ...activeBoard.nodes.filter((n) => n.type !== 'frame').map((n) => n.zIndex)
      );
      let newNode: CanvasNode;
      if (type === 'frame') {
        const count = activeBoard.nodes.filter((n) => n.type === 'frame').length + 1;
        newNode = {
          id: tempId, type: 'frame', title: `Phase ${count} Zone`, phaseLabel: String(count).padStart(2, '0'),
          tone: 'neutral', createdBy: 'operator', x, y, width: 440, height: 480, zIndex: 1,
        } as FrameNode;
      } else if (type === 'memory') {
        newNode = {
          id: tempId, type: 'memory', title: 'Shared Team Memory', x, y, width: 356, height: 260, zIndex: maxZ + 1,
          entries: [{ id: uid('mem'), category: 'Convention', text: 'Pin decisions or rules here.', source: 'Operator', updatedAt: nowLabel() }],
        } as MemoryNode;
      } else {
        newNode = {
          id: tempId, type: 'sticky', color: 'butter', text: 'Double-click to leave a spatial note…', author: 'Operator',
          x, y, width: 220, height: 132, zIndex: maxZ + 2,
        } as StickyNode;
      }
      updateActiveBoard((b) => ({ ...b, nodes: [...b.nodes, newNode], updatedAt: nowLabel() }));
      return tempId;
    },
    [activeBoard, hubConnected, replaceBoard, updateActiveBoard]
  );

  // Optimistic dragging synced to Hub on drop
  const activeBoardRef = useRef<Board>(activeBoard);
  activeBoardRef.current = activeBoard;

  const beginNodeDrag = useCallback(() => {
    dragSnapshotRef.current = activeBoardRef.current;
  }, []);

  const moveNodesBy = useCallback(
    (selectedIds: string[], dx: number, dy: number, snapGrid: boolean) => {
      if (!dragSnapshotRef.current) return;
      const baseBoard = dragSnapshotRef.current;
      const moveSet = new Set<string>(selectedIds);

      for (const id of selectedIds) {
        const node = baseBoard.nodes.find((n) => n.id === id);
        if (node && node.type === 'frame') {
          for (const candidate of baseBoard.nodes) {
            if (isNodeInsideFrame(candidate, node)) {
              moveSet.add(candidate.id);
            }
          }
        }
      }

      const snap = (val: number) => (snapGrid ? Math.round(val / 20) * 20 : Math.round(val));
      updateActiveBoard(
        (b) => ({
          ...b,
          nodes: b.nodes.map((node) => {
            if (!moveSet.has(node.id)) return node;
            const orig = baseBoard.nodes.find((o) => o.id === node.id);
            if (!orig) return node;
            return { ...node, x: snap(orig.x + dx), y: snap(orig.y + dy) };
          }),
        }),
        false
      );
    },
    [updateActiveBoard]
  );

  const commitNodeDrag = useCallback(() => {
    if (dragSnapshotRef.current) {
      const before = dragSnapshotRef.current;
      setHistory((h) => ({
        past: [...h.past.slice(-(MAX_HISTORY - 1)), before],
        future: [],
      }));
      dragSnapshotRef.current = null;
      if (hubConnected) {
        const cur = activeBoardRef.current;
        const seq = ++layoutCommitSeqRef.current;
        inFlightLayoutBoardIdRef.current = cur.id;
        void hubApi.batchNodes(cur.id, cur.nodes).finally(() => {
          if (layoutCommitSeqRef.current === seq) {
            inFlightLayoutBoardIdRef.current = null;
          }
        });
      }
    }
  }, [hubConnected]);

  const resizeFrame = useCallback(
    (frameId: string, width: number, height: number) => {
      updateActiveBoard(
        (b) => ({
          ...b,
          nodes: b.nodes.map((n) =>
            n.id === frameId && n.type === 'frame'
              ? { ...n, width: Math.max(300, Math.round(width)), height: Math.max(240, Math.round(height)) }
              : n
          ),
        }),
        false
      );
    },
    [updateActiveBoard]
  );

  const updateNode = useCallback(
    <T extends CanvasNode>(nodeId: string, patch: Partial<T>, record = true) => {
      const current = activeBoardRef.current;
      const existing = current.nodes.find((n) => n.id === nodeId);
      if (!existing) return;
      const updatedNode = { ...existing, ...patch } as CanvasNode;
      updateActiveBoard(
        (b) => ({
          ...b,
          nodes: b.nodes.map((n) => (n.id === nodeId ? ({ ...n, ...patch } as CanvasNode) : n)),
          updatedAt: nowLabel(),
        }),
        record
      );
      if (hubConnected) {
        const seq = ++nodeEditSeqRef.current;
        pendingNodeEditsRef.current.set(nodeId, {
          boardId: current.id,
          seq,
          node: updatedNode,
        });
        void hubApi.batchNodes(current.id, [updatedNode]).finally(() => {
          if (pendingNodeEditsRef.current.get(nodeId)?.seq === seq) {
            pendingNodeEditsRef.current.delete(nodeId);
          }
        });
      }
    },
    [hubConnected, updateActiveBoard]
  );

  const deleteNodes = useCallback(
    (ids: string[]) => {
      if (ids.length === 0) return;
      if (hubConnected) {
        void hubApi.deleteNodes(activeBoard.id, ids).then(replaceBoard);
        pushToast(`Removed ${ids.length} item${ids.length > 1 ? 's' : ''}`, 'Cmd/Ctrl+Z to undo');
        return;
      }
      const idSet = new Set(ids);
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.filter((n) => !idSet.has(n.id)),
        edges: b.edges.filter((e) => !idSet.has(e.sourceId) && !idSet.has(e.targetId)),
        inboxItems: b.inboxItems.filter((item) => !idSet.has(item.nodeId)),
        updatedAt: nowLabel(),
      }));
      pushToast(`Removed ${ids.length} item${ids.length > 1 ? 's' : ''}`, 'Cmd/Ctrl+Z to undo');
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const duplicateNodes = useCallback(
    (ids: string[]): string[] => {
      const allowedIds = ids.filter((id) => {
        const n = activeBoard.nodes.find((node) => node.id === id);
        return n && (n.type === 'sticky' || n.type === 'frame' || n.type === 'memory');
      });
      if (allowedIds.length === 0) {
        pushToast('Ask Orchestrator to clone tasks', 'Agent pods and wiring are managed by Orchestrator');
        return [];
      }
      const created: string[] = [];
      for (const id of allowedIds) {
        const orig = activeBoard.nodes.find((n) => n.id === id);
        if (!orig || (orig.type !== 'sticky' && orig.type !== 'frame' && orig.type !== 'memory')) continue;
        created.push(addOperatorNodeAt(orig.type, orig.x + 36, orig.y + 36));
      }
      return created;
    },
    [activeBoard.nodes, addOperatorNodeAt, pushToast]
  );

  const bringToFront = useCallback(
    (ids: string[]) => {
      updateActiveBoard((b) => {
        const maxZ = Math.max(10, ...b.nodes.map((n) => n.zIndex));
        const idSet = new Set(ids);
        return {
          ...b,
          nodes: b.nodes.map((n) =>
            idSet.has(n.id) && n.type !== 'frame' ? { ...n, zIndex: maxZ + 1 } : n
          ),
        };
      }, false);
    },
    [updateActiveBoard]
  );

  // OMNIPOTENT ORCHESTRATOR CHAT (routed through Go Hub when connected)
  const sendOrchestratorMessage = useCallback(
    (text: string, onFocusNode?: (nodeId: string) => void, options?: OrchestratorOptions) => {
      const trimmed = text.trim();
      const hasAttachments = Boolean(options?.attachmentIds?.length);
      if (!trimmed && !hasAttachments) return;
      const targetBoardId = activeBoard.id;

      if (hubConnected) {
        // Optimistically display Operator's message immediately (replaced cleanly by server board on return)
        const tempId = uid('chat-opt');
        updateActiveBoard(
          (b) => ({
            ...b,
            orchestratorThinking: true,
            orchestratorThinkingSteps: ['Sending message to Hub Orchestrator…'],
            chatMessages: [
              ...b.chatMessages,
              {
                id: tempId,
                sender: 'operator',
                text: trimmed || `Attached ${options?.attachmentIds?.length} file(s).`,
                timestamp: 'Just now',
                attachmentIds: options?.attachmentIds,
                category: options?.replyToMessageId ? 'inquiry' : options?.goalId ? 'goal' : 'standalone',
                goalId: options?.goalId,
                parentMessageId: options?.replyToMessageId,
              },
            ],
          }),
          false
        );
        adjustLocalThinking(targetBoardId, 1);
        void hubApi
          .sendOrchestratorMessage(targetBoardId, trimmed, options)
          .then((res) => {
            replaceBoard(res.board);
            if (Array.isArray(res.teams)) {
              const scopedBoardId = res.board?.id || targetBoardId;
              setTeams((prev) => mergeWorkspaceTeams(prev, scopedBoardId, res.teams.map(normalizeTeam)));
            }
            if (activeBoardIdRef.current === targetBoardId) {
              if (res.toast?.title) pushToast(res.toast.title, res.toast.detail, res.toast.tone);
              if (res.focusNodeId && onFocusNode) {
                window.setTimeout(() => {
                  if (activeBoardIdRef.current === targetBoardId) {
                    onFocusNode(res.focusNodeId!);
                  }
                }, 80);
              }
            }
          })
          .catch((err) => {
            setBoards((prev) =>
              prev.map((b) =>
                b.id === targetBoardId
                  ? {
                      ...b,
                      orchestratorThinking: false,
                      orchestratorThinkingSteps: [],
                      chatMessages: b.chatMessages.filter((m) => m.id !== tempId),
                    }
                  : b
              )
            );
            if (activeBoardIdRef.current === targetBoardId) {
              pushToast('Orchestrator error', err instanceof Error ? err.message : 'Request failed', 'warning');
            }
          })
          .finally(() => adjustLocalThinking(targetBoardId, -1));
        return;
      }

      adjustLocalThinking(targetBoardId, 1);
      window.setTimeout(() => {
        let targetFocus: string | undefined;
        let nextTeams: AgentTeam[] | undefined;
        let resultToast: { title: string; detail?: string; tone?: ToastMessage['tone'] } | undefined;

        setBoards((prevBoards) => {
          const target = prevBoards.find((b) => b.id === targetBoardId);
          if (!target) return prevBoards;
          const scopedTeams = teamsForWorkspace(teams, target.id);
          const res = processOrchestratorMessage(target, trimmed, scopedTeams, personas, skills, devices, options);
          targetFocus = res.focusNodeId;
          nextTeams = res.updatedTeams;
          resultToast = res.toast;
          if (activeBoardIdRef.current === targetBoardId) {
            setHistory((h) => ({
              past: [...h.past.slice(-(MAX_HISTORY - 1)), target],
              future: [],
            }));
          }
          return prevBoards.map((b) => (b.id === targetBoardId ? res.board : b));
        });

        if (nextTeams) {
          const updated = nextTeams;
          setTeams((prev) => mergeWorkspaceTeams(prev, targetBoardId, updated.map(normalizeTeam)));
        }
        adjustLocalThinking(targetBoardId, -1);
        if (activeBoardIdRef.current === targetBoardId) {
          if (resultToast) pushToast(resultToast.title, resultToast.detail, resultToast.tone);
          if (targetFocus && onFocusNode) {
            window.setTimeout(() => {
              if (activeBoardIdRef.current === targetBoardId) {
                onFocusNode(targetFocus!);
              }
            }, 80);
          }
        }
      }, 320);
    },
    [activeBoard.id, adjustLocalThinking, devices, hubConnected, personas, pushToast, replaceBoard, skills, teams, updateActiveBoard]
  );

  const sendAgentMessage = useCallback(
    (agentId: string, text: string, attachmentIds: string[]) => {
      if (!hubConnected) return;
      const targetBoardId = activeBoard.id;
      void hubApi
        .sendAgentMessage(targetBoardId, agentId, text.trim(), attachmentIds)
        .then((res) => {
          if (res.board) replaceBoard(res.board);
          if (activeBoardIdRef.current === targetBoardId) pushToast('Sent to agent', undefined, 'success');
        })
        .catch((err) => {
          if (activeBoardIdRef.current === targetBoardId) {
            pushToast('Could not message agent', err instanceof Error ? err.message : 'Request failed', 'warning');
          }
        });
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard]
  );

  // Browser handoff: take over / hand back / decline. The hub returns the updated board.
  const browserHandoff = useCallback(
    (agentId: string, action: 'takeover' | 'handback' | 'decline', note?: string) => {
      if (!hubConnected) return;
      const targetBoardId = activeBoard.id;
      const call =
        action === 'takeover'
          ? hubApi.browserTakeover(targetBoardId, agentId)
          : action === 'handback'
            ? hubApi.browserHandBack(targetBoardId, agentId, note)
            : hubApi.browserDecline(targetBoardId, agentId, note);
      void call
        .then((res) => {
          if (res.board) replaceBoard(res.board);
          if (activeBoardIdRef.current !== targetBoardId) return;
          if (action === 'takeover') pushToast('You have the browser', 'Agent is paused until you hand back', 'success');
          else if (action === 'handback') pushToast('Handed back to agent', note?.trim() || undefined, 'success');
          else pushToast('Handoff declined', 'Agent will continue without you', 'default');
        })
        .catch((err) => {
          if (activeBoardIdRef.current === targetBoardId) {
            pushToast('Browser handoff failed', err instanceof Error ? err.message : 'Request failed', 'warning');
          }
        });
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard]
  );

  // Notify when an agent newly asks for a human. Existing handoffs on first load are not re-announced.
  const seenHandoffsRef = useRef<{ boardId: string; ids: Set<string> } | null>(null);
  useEffect(() => {
    const pending = activeBoard.nodes.flatMap((n) =>
      n.type === 'agent' && n.browser?.handoff?.status === 'pending' ? [{ agent: n, handoff: n.browser.handoff }] : []
    );
    const seen = seenHandoffsRef.current;
    if (!seen || seen.boardId !== activeBoard.id) {
      seenHandoffsRef.current = { boardId: activeBoard.id, ids: new Set(pending.map((p) => p.handoff.id)) };
      return;
    }
    for (const { agent, handoff } of pending) {
      if (seen.ids.has(handoff.id)) continue;
      seen.ids.add(handoff.id);
      pushToast(`${agent.persona} needs you: ${handoffLabel(handoff.kind)}`, handoff.reason, 'warning', 10000);
    }
  }, [activeBoard.id, activeBoard.nodes, pushToast]);

  const closeGoal = useCallback(
    (goalId: string) => {
      if (hubConnected) {
        void hubApi.closeGoal(activeBoard.id, goalId).then((res) => {
          replaceBoard(res.board);
          if (res.archived?.goal.title) {
            pushToast('Goal closed & archived', `"${res.archived.goal.title}" moved to Workspace History`, 'success');
          }
        });
        return;
      }
      let archivedTitle = '';
      updateActiveBoard((b) => {
        const res = closeGoalOnBoard(b, goalId, activeTeam?.name ?? 'Active Team');
        if (res.archived) archivedTitle = res.archived.goal.title;
        return res.board;
      });
      if (archivedTitle) {
        pushToast('Goal closed & archived', `"${archivedTitle}" moved to Workspace History`, 'success');
      }
    },
    [activeBoard.id, activeTeam?.name, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const reopenArchivedGoal = useCallback(
    (archivedId: string) => {
      if (hubConnected) {
        void hubApi.reopenArchive(activeBoard.id, archivedId).then((b) => {
          replaceBoard(b);
          pushToast('Goal restored to canvas', 'Tasks and outputs reopened on board', 'success');
        });
        return;
      }
      updateActiveBoard((b) => reopenArchivedGoalOnBoard(b, archivedId));
      pushToast('Goal restored to canvas', 'Tasks and outputs reopened on board', 'success');
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const resolveInboxItem = useCallback(
    (
      itemId: string,
      resolution: string,
      actionType: 'approve' | 'deny' | 'answer',
      pinToMemory = false
    ) => {
      if (hubConnected) {
        void hubApi.resolveInbox(activeBoard.id, itemId, actionType, resolution, pinToMemory).then((b) => {
          replaceBoard(b);
          pushToast(
            actionType === 'deny' ? 'Action blocked' : 'Gate resolved',
            pinToMemory ? 'Pinned to Shared Team Memory' : resolution,
            actionType === 'deny' ? 'warning' : 'success'
          );
        });
        return;
      }
      updateActiveBoard((b) => {
        const item = b.inboxItems.find((i) => i.id === itemId);
        if (!item) return b;
        const nextInbox = b.inboxItems.map((i) =>
          i.id === itemId ? { ...i, status: 'resolved' as const, resolution } : i
        );
        const nextNodes = b.nodes.map((node) => {
          if (node.id === item.nodeId && node.type === 'agent') {
            return actionType === 'deny'
              ? { ...node, status: 'paused' as const, pendingGateId: undefined }
              : { ...node, status: 'running' as const, pendingGateId: undefined };
          }
          if (node.id === item.nodeId && node.type === 'diff') {
            return { ...node, reviewStatus: actionType === 'deny' ? ('changes_requested' as const) : ('approved' as const) };
          }
          if (pinToMemory && node.type === 'memory') {
            return {
              ...node,
              entries: [{ id: uid('mem'), category: 'Decision' as const, text: `${item.title}: ${resolution}`, source: 'Operator Decision', updatedAt: nowLabel() }, ...node.entries],
            };
          }
          return node;
        });
        return { ...b, nodes: nextNodes, inboxItems: nextInbox, updatedAt: nowLabel() };
      });
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const addDiffComment = useCallback(
    (diffId: string, text: string, lineNumber?: number) => {
      const trimmed = text.trim();
      if (!trimmed) return;
      if (hubConnected) {
        void hubApi.addDiffComment(activeBoard.id, diffId, trimmed, lineNumber).then(replaceBoard);
        return;
      }
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          n.id === diffId && n.type === 'diff'
            ? {
                ...n,
                comments: [
                  ...n.comments,
                  { id: uid('cmt'), lineNumber, author: 'Operator', text: trimmed, createdAt: nowLabel(), resolved: false },
                ],
              }
            : n
        ),
      }));
    },
    [activeBoard.id, hubConnected, replaceBoard, updateActiveBoard]
  );

  const resolveDiffComment = useCallback(
    (diffId: string, commentId: string) => {
      if (hubConnected) {
        void hubApi.toggleDiffComment(activeBoard.id, diffId, commentId).then(replaceBoard);
        return;
      }
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          n.id === diffId && n.type === 'diff'
            ? { ...n, comments: n.comments.map((c) => (c.id === commentId ? { ...c, resolved: !c.resolved } : c)) }
            : n
        ),
      }));
    },
    [activeBoard.id, hubConnected, replaceBoard, updateActiveBoard]
  );

  const approveDiff = useCallback(
    (diffId: string) => {
      if (hubConnected) {
        void hubApi.approveDiff(activeBoard.id, diffId).then((b) => {
          replaceBoard(b);
          pushToast('Artifact approved', 'Downstream Orchestrator gates unblocked', 'success');
        });
        return;
      }
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) => (n.id === diffId && n.type === 'diff' ? { ...n, reviewStatus: 'approved' } : n)),
      }));
      pushToast('Artifact approved', 'Downstream Orchestrator gates unblocked', 'success');
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const requestDiffChanges = useCallback(
    (diffId: string, feedbackNote?: string) => {
      if (hubConnected) {
        void hubApi.requestDiffChanges(activeBoard.id, diffId, feedbackNote).then((b) => {
          replaceBoard(b);
          pushToast('Changes requested', 'Orchestrator routed revision to owning member', 'warning');
        });
        return;
      }
      updateActiveBoard((b) => {
        const diff = b.nodes.find((n): n is DiffNode => n.id === diffId && n.type === 'diff');
        if (!diff) return b;
        return {
          ...b,
          nodes: b.nodes.map((n) => (n.id === diffId && n.type === 'diff' ? { ...n, reviewStatus: 'changes_requested' } : n)),
        };
      });
      pushToast('Changes requested', 'Orchestrator routed revision to owning member', 'warning');
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const addMemoryEntry = useCallback(
    (memoryNodeId: string | null, text: string, category: MemoryEntry['category'] = 'Decision') => {
      const trimmed = text.trim();
      if (!trimmed) return;
      if (hubConnected) {
        void hubApi.addMemory(activeBoard.id, memoryNodeId, trimmed, category).then((b) => {
          replaceBoard(b);
          pushToast('Pinned to Shared Memory', trimmed);
        });
        return;
      }
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          n.type === 'memory' && (!memoryNodeId || n.id === memoryNodeId)
            ? { ...n, entries: [{ id: uid('mem'), category, text: trimmed, source: 'Operator', updatedAt: nowLabel() }, ...n.entries] }
            : n
        ),
      }));
      pushToast('Pinned to Shared Memory', trimmed);
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const removeMemoryEntry = useCallback(
    (memoryNodeId: string, entryId: string) => {
      if (hubConnected) {
        void hubApi.deleteMemory(activeBoard.id, memoryNodeId, entryId).then(replaceBoard);
        return;
      }
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          n.id === memoryNodeId && n.type === 'memory'
            ? { ...n, entries: n.entries.filter((e) => e.id !== entryId) }
            : n
        ),
      }));
    },
    [activeBoard.id, hubConnected, replaceBoard, updateActiveBoard]
  );

  const setStickyColor = useCallback(
    (ids: string[], color: StickyColor) => {
      const idSet = new Set(ids);
      const current = activeBoardRef.current;
      const patched: CanvasNode[] = current.nodes
        .filter((n) => idSet.has(n.id) && n.type === 'sticky')
        .map((n) => ({ ...n, color }));
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          idSet.has(n.id) && n.type === 'sticky' ? { ...n, color } : n
        ),
      }));
      if (hubConnected && patched.length > 0) {
        const seq = ++nodeEditSeqRef.current;
        for (const node of patched) {
          pendingNodeEditsRef.current.set(node.id, { boardId: current.id, seq, node });
        }
        void hubApi.batchNodes(current.id, patched).finally(() => {
          for (const node of patched) {
            if (pendingNodeEditsRef.current.get(node.id)?.seq === seq) {
              pendingNodeEditsRef.current.delete(node.id);
            }
          }
        });
      }
    },
    [hubConnected, updateActiveBoard]
  );

  const saveSkill = useCallback(
    (skill: Omit<Skill, 'id'> & { id?: string }) => {
      if (hubConnected) {
        void hubApi.saveSkill(skill).then((saved) => {
          setSkills((prev) =>
            prev.some((s) => s.id === saved.id)
              ? prev.map((s) => (s.id === saved.id ? saved : s))
              : [saved, ...prev]
          );
          pushToast('Library skill saved', saved.name, 'success');
        });
        return;
      }
      const created: Skill = { ...skill, id: skill.id ?? uid('skill') };
      setSkills((prev) => (skill.id ? prev.map((s) => (s.id === created.id ? created : s)) : [created, ...prev]));
    },
    [hubConnected, pushToast]
  );

  const toggleSkillEnabled = useCallback(
    (skillId: string) => {
      const target = skills.find((s) => s.id === skillId);
      if (!target) return;
      saveSkill({ ...target, enabled: !target.enabled });
    },
    [saveSkill, skills]
  );

  const deleteSkill = useCallback(
    (skillId: string) => {
      if (hubConnected) void hubApi.deleteSkill(skillId);
      setSkills((prev) => prev.filter((s) => s.id !== skillId));
      pushToast('Skill removed from Library');
    },
    [hubConnected, pushToast]
  );

  const savePersona = useCallback(
    (persona: Omit<PersonaProfile, 'id'> & { id?: string }) => {
      if (hubConnected) {
        void hubApi.savePersona(persona).then((saved) => {
          setPersonas((prev) =>
            prev.some((p) => p.id === saved.id)
              ? prev.map((p) => (p.id === saved.id ? saved : p))
              : [saved, ...prev]
          );
          pushToast('Library persona saved', saved.name, 'success');
        });
        return;
      }
      const created: PersonaProfile = { ...persona, id: persona.id ?? uid('persona') };
      setPersonas((prev) => (persona.id ? prev.map((p) => (p.id === created.id ? created : p)) : [created, ...prev]));
    },
    [hubConnected, pushToast]
  );

  const deletePersona = useCallback(
    (personaId: string) => {
      if (personas.length <= 1) return;
      if (hubConnected) void hubApi.deletePersona(personaId);
      setPersonas((prev) => prev.filter((p) => p.id !== personaId));
      pushToast('Persona removed from Library');
    },
    [hubConnected, personas.length, pushToast]
  );

  const activateTeamOnBoard = useCallback(
    (teamId: string, teamName?: string) => {
      const workspaceId = activeBoard.id;
      const resolvedName = workspaceTeams.find((x) => x.id === teamId)?.name ?? teamName ?? teamId;
      if (hubConnected) {
        void hubApi
          .setActiveTeam(workspaceId, teamId)
          .then((b) => {
            replaceBoard(b);
            pushToast('Active team updated', resolvedName, 'success');
          })
          .catch((err) => {
            pushToast(
              'Could not activate team',
              err instanceof Error ? err.message : 'Request failed',
              'warning'
            );
          });
        return;
      }
      updateActiveBoard((b) => ({ ...b, activeTeamId: teamId, updatedAt: nowLabel() }));
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard, workspaceTeams]
  );

  const saveTeam = useCallback(
    (team: TeamInput, activateImmediately = false) => {
      const workspaceId = activeBoard.id;
      if (hubConnected) {
        void hubApi
          .saveTeam(workspaceId, team)
          .then((saved) => {
            const normalized = normalizeTeam(saved);
            setTeams((prev) =>
              prev.some((t) => t.id === normalized.id)
                ? prev.map((t) => (t.id === normalized.id ? normalized : t))
                : [normalized, ...prev]
            );
            if (activateImmediately) {
              void hubApi
                .setActiveTeam(workspaceId, normalized.id)
                .then((b) => {
                  replaceBoard(b);
                  pushToast('Active team updated', normalized.name, 'success');
                })
                .catch(() => {
                  pushToast('Team saved', `${normalized.name} is not allowed in this workspace`, 'warning');
                });
            } else {
              pushToast('Team saved', `${normalized.name} · ${normalized.members.length} members`, 'success');
            }
          })
          .catch((err) => {
            pushToast(
              'Could not save team',
              err instanceof Error ? err.message : 'Request failed',
              'warning'
            );
          });
        return;
      }
      const created: AgentTeam = { ...team, id: team.id ?? uid('team') };
      setTeams((prev) => (team.id ? prev.map((t) => (t.id === created.id ? created : t)) : [created, ...prev]));
      if (activateImmediately) activateTeamOnBoard(created.id, created.name);
    },
    [activeBoard.id, activateTeamOnBoard, hubConnected, pushToast, replaceBoard]
  );

  const deleteTeam = useCallback(
    (teamId: string) => {
      if (workspaceTeams.length <= 1) return;
      const workspaceId = activeBoard.id;
      if (hubConnected) void hubApi.deleteTeam(workspaceId, teamId);
      setTeams((prev) => prev.filter((t) => t.id !== teamId));
      setBoards((prev) =>
        prev.map((b) =>
          b.id === workspaceId && b.activeTeamId === teamId
            ? { ...b, activeTeamId: '', updatedAt: nowLabel() }
            : b
        )
      );
      pushToast('Team deleted');
    },
    [activeBoard.id, hubConnected, pushToast, workspaceTeams.length]
  );

  const pairDevice = useCallback(
    (device: Omit<ClientDevice, 'id' | 'lastSeen'>) => {
      if (hubConnected) {
        void hubApi.createManualDevice(device).then((created) => {
          setDevices((prev) => [created, ...prev]);
          pushToast('Client device paired', `${created.name} · ${created.installedClis.length} CLIs detected`, 'success');
        });
        return;
      }
      const created: ClientDevice = { ...device, id: uid('dev'), lastSeen: 'Connected now' };
      setDevices((prev) => [created, ...prev]);
      pushToast('Client device paired', created.name, 'success');
    },
    [hubConnected, pushToast]
  );

  const toggleDeviceStatus = useCallback(
    (deviceId: string) => {
      if (hubConnected) {
        void hubApi.toggleDeviceStatus(deviceId).then(setDevices);
        return;
      }
      setDevices((prev) =>
        prev.map((d) =>
          d.id === deviceId ? { ...d, status: d.status === 'offline' ? 'online' : 'offline' } : d
        )
      );
    },
    [hubConnected]
  );

  const addDeviceDirectory = useCallback(
    (deviceId: string, dir: Omit<DeviceDirectory, 'id'>) => {
      if (hubConnected) {
        void hubApi.addDeviceDirectory(deviceId, dir).then((created) => {
          setDevices((prev) =>
            prev.map((d) => (d.id === deviceId ? { ...d, directories: [...d.directories, created] } : d))
          );
          pushToast('Folder indexed', created.path);
        });
        return;
      }
      const newDir: DeviceDirectory = { ...dir, id: uid('dir') };
      setDevices((prev) =>
        prev.map((d) => (d.id === deviceId ? { ...d, directories: [...d.directories, newDir] } : d))
      );
    },
    [hubConnected, pushToast]
  );

  const removeDevice = useCallback(
    (deviceId: string) => {
      if (hubConnected) void hubApi.deleteDevice(deviceId);
      setDevices((prev) => prev.filter((d) => d.id !== deviceId));
      pushToast('Client device unpaired');
    },
    [hubConnected, pushToast]
  );

  const toggleMountDirectoryOnBoard = useCallback(
    (deviceId: string, directoryId: string) => {
      if (hubConnected) {
        void hubApi.toggleMount(activeBoard.id, deviceId, directoryId).then((b) => {
          replaceBoard(b);
          pushToast('Workspace mounts updated', undefined, 'success');
        });
        return;
      }
      updateActiveBoard((b) => {
        const list = b.mountedDirectories ?? [];
        const exists = list.some((m) => m.deviceId === deviceId && m.directoryId === directoryId);
        return {
          ...b,
          mountedDirectories: exists
            ? list.filter((m) => !(m.deviceId === deviceId && m.directoryId === directoryId))
            : [...list, { deviceId, directoryId }],
        };
      });
    },
    [activeBoard.id, hubConnected, pushToast, replaceBoard, updateActiveBoard]
  );

  const tidyLayout = useCallback(
    (viewportSize?: { width: number; height: number }) => {
      const targetBoard = activeBoardRef.current;
      let seq = 0;
      runResponsiveTidy({
        board: targetBoard,
        viewportSize,
        onRecordHistory: (before) => {
          setHistory((h) => ({
            past: [...h.past.slice(-(MAX_HISTORY - 1)), before],
            future: [],
          }));
        },
        onStart: (boardId) => {
          seq = ++layoutCommitSeqRef.current;
          inFlightLayoutBoardIdRef.current = boardId;
        },
        onApplyFrame: (positions, viewport) => {
          updateActiveBoard((b) => {
            if (b.id !== targetBoard.id) return b;
            saveViewport(b.id, viewport);
            return { ...applyLayoutPositionsToBoard(b, positions, viewport), updatedAt: nowLabel() };
          }, false);
        },
        onComplete: (boardId, finalNodes) => {
          if (hubConnected) {
            void hubApi.batchNodes(boardId, finalNodes).finally(() => {
              if (layoutCommitSeqRef.current === seq) {
                inFlightLayoutBoardIdRef.current = null;
              }
            });
          } else if (layoutCommitSeqRef.current === seq) {
            inFlightLayoutBoardIdRef.current = null;
          }
          pushToast('Workspace auto-tidied', 'Aligned goal frames, dependency lanes, and cards');
        },
      });
    },
    [hubConnected, pushToast, updateActiveBoard]
  );

  const exportBoardJson = useCallback(() => {
    const bundle = { schemaVersion: 5, board: activeBoard, devices, teams: workspaceTeams, personas, skills };
    const blob = new Blob([JSON.stringify(bundle, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${activeBoard.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.teef.json`;
    a.click();
    URL.revokeObjectURL(url);
    pushToast('Exported workspace snapshot', a.download, 'success');
  }, [activeBoard, devices, workspaceTeams, personas, skills, pushToast]);

  const importBoardJson = useCallback(
    (file: File) => {
      const reader = new FileReader();
      reader.onload = () => {
        try {
          const parsed = JSON.parse(String(reader.result));
          if (hubConnected) {
            void hubApi.importWorkspace(parsed).then(({ board, snapshot }) => {
              applySnapshot(snapshot);
              switchToBoard(board.id);
              pushToast('Workspace imported', board.name, 'success');
            });
            return;
          }
          const boardData = parsed.board ?? parsed;
          const importedId = uid('board-imp');
          let nextActiveTeamId = '';
          if (Array.isArray(parsed.teams) && parsed.teams.length > 0) {
            const idMap = new Map<string, string>();
            const importedTeams: AgentTeam[] = (parsed.teams as AgentTeam[]).map((t) => {
              const newId = uid('team');
              idMap.set(t.id, newId);
              return normalizeTeam({ ...t, id: newId, allowedWorkspaceIds: [importedId] });
            });
            nextActiveTeamId = idMap.get(boardData.activeTeamId) ?? '';
            setTeams((prev) => [...prev, ...importedTeams]);
          }
          const imported: Board = {
            ...boardData,
            id: importedId,
            activeTeamId: nextActiveTeamId,
            updatedAt: nowLabel(),
          };
          setBoards((prev) => [...prev, imported]);
          switchToBoard(imported.id);
          pushToast('Workspace imported', imported.name, 'success');
        } catch (err) {
          pushToast('Import failed', err instanceof Error ? err.message : 'Invalid JSON', 'warning');
        }
      };
      reader.readAsText(file);
    },
    [applySnapshot, hubConnected, pushToast, switchToBoard]
  );

  return {
    boards,
    activeBoard,
    skills,
    personas,
    teams,
    workspaceTeams,
    devices,
    activeTeam,
    orchestratorThinking,
    orchestratorThinkingSteps,
    hubConnected,
    simMode: Boolean(authStatus.simMode),
    authLoading,
    authStatus,
    refreshAuthAndState,
    theme,
    toasts,
    canUndo: history.past.length > 0,
    canRedo: history.future.length > 0,
    toggleTheme,
    dismissToast,
    selectBoard,
    createNewBoard,
    updateWorkspaceSettings,
    deleteWorkspace,
    resetPresets,
    toggleSimulation,
    setViewport,
    undo,
    redo,
    addOperatorNodeAt,
    beginNodeDrag,
    moveNodesBy,
    commitNodeDrag,
    resizeFrame,
    updateNode,
    deleteNodes,
    duplicateNodes,
    bringToFront,
    sendOrchestratorMessage,
    sendAgentMessage,
    browserHandoff,
    closeGoal,
    reopenArchivedGoal,
    resolveInboxItem,
    addDiffComment,
    resolveDiffComment,
    approveDiff,
    requestDiffChanges,
    addMemoryEntry,
    removeMemoryEntry,
    setStickyColor,
    saveSkill,
    toggleSkillEnabled,
    deleteSkill,
    savePersona,
    deletePersona,
    saveTeam,
    deleteTeam,
    activateTeamOnBoard,
    pairDevice,
    toggleDeviceStatus,
    addDeviceDirectory,
    removeDevice,
    toggleMountDirectoryOnBoard,
    tidyLayout,
    exportBoardJson,
    importBoardJson,
  };
}
