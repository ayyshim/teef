import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  INITIAL_DEVICES,
  INITIAL_PERSONAS,
  INITIAL_SKILLS,
  INITIAL_TEAMS,
} from '../data/ideCatalog';
import { createBlankBoard, createInitialBoards } from '../data/presets';
import {
  autoTidyBoard,
  closeGoalOnBoard,
  isNodeInsideFrame,
  nowLabel,
  OrchestratorOptions,
  processOrchestratorMessage,
  reopenArchivedGoalOnBoard,
  stepBoardSimulation,
} from '../engine/simulator';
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
  ToastMessage,
  ViewportState,
} from '../types/board';

const STORAGE_KEY = 'reef-agentic-hub-v5';
const THEME_KEY = 'reef-theme-v1';
const MAX_HISTORY = 30;

function uid(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}-${Date.now().toString(36).slice(-4)}`;
}

interface PersistedWorkspace {
  boards: Board[];
  activeId: string;
  skills: Skill[];
  personas: PersonaProfile[];
  teams: AgentTeam[];
  devices: ClientDevice[];
}

function loadSavedWorkspace(): PersistedWorkspace {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed.boards) && parsed.boards.length > 0) {
        return {
          boards: parsed.boards,
          activeId: parsed.activeId || parsed.boards[0].id,
          skills: Array.isArray(parsed.skills) && parsed.skills.length > 0 ? parsed.skills : INITIAL_SKILLS,
          personas:
            Array.isArray(parsed.personas) && parsed.personas.length > 0
              ? parsed.personas
              : INITIAL_PERSONAS,
          teams:
            Array.isArray(parsed.teams) &&
            parsed.teams.length > 0 &&
            Array.isArray(parsed.teams[0].members)
              ? parsed.teams
              : INITIAL_TEAMS,
          devices:
            Array.isArray(parsed.devices) && parsed.devices.length > 0
              ? parsed.devices
              : INITIAL_DEVICES,
        };
      }
    }
  } catch {
    // fallback to defaults
  }
  const initial = createInitialBoards();
  return {
    boards: initial,
    activeId: initial[0].id,
    skills: INITIAL_SKILLS,
    personas: INITIAL_PERSONAS,
    teams: INITIAL_TEAMS,
    devices: INITIAL_DEVICES,
  };
}

export function useBoardStore() {
  const initialData = useMemo(() => loadSavedWorkspace(), []);
  const [boards, setBoards] = useState<Board[]>(initialData.boards);
  const [activeBoardId, setActiveBoardId] = useState<string>(initialData.activeId);
  const [skills, setSkills] = useState<Skill[]>(initialData.skills);
  const [personas, setPersonas] = useState<PersonaProfile[]>(initialData.personas);
  const [teams, setTeams] = useState<AgentTeam[]>(initialData.teams);
  const [devices, setDevices] = useState<ClientDevice[]>(initialData.devices);
  const [orchestratorThinking, setOrchestratorThinking] = useState(false);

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

  const activeTeam = useMemo(
    () => teams.find((t) => t.id === activeBoard?.activeTeamId) ?? teams[0],
    [teams, activeBoard]
  );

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

  useEffect(() => {
    try {
      const payload: PersistedWorkspace = {
        boards,
        activeId: activeBoardId,
        skills,
        personas,
        teams,
        devices,
      };
      localStorage.setItem(STORAGE_KEY, JSON.stringify(payload));
    } catch {
      // ignore quota errors
    }
  }, [boards, activeBoardId, skills, personas, teams, devices]);

  const pushToast = useCallback(
    (title: string, detail?: string, tone: ToastMessage['tone'] = 'default') => {
      const id = uid('toast');
      setToasts((prev) => [...prev.slice(-3), { id, title, detail, tone }]);
      window.setTimeout(() => {
        setToasts((prev) => prev.filter((t) => t.id !== id));
      }, 3400);
    },
    []
  );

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

  // Simulation heartbeat
  const simRunning = activeBoard?.simulationRunning ?? false;
  useEffect(() => {
    if (!simRunning) return;
    const timer = window.setInterval(() => {
      updateActiveBoard((b) => stepBoardSimulation(b), false);
    }, 3000);
    return () => window.clearInterval(timer);
  }, [simRunning, updateActiveBoard]);

  // Undo / Redo
  const undo = useCallback(() => {
    setHistory((h) => {
      if (h.past.length === 0) return h;
      const previous = h.past[h.past.length - 1];
      const nextPast = h.past.slice(0, -1);
      setBoards((prevBoards) =>
        prevBoards.map((b) => (b.id === activeBoardId ? previous : b))
      );
      return {
        past: nextPast,
        future: activeBoard ? [activeBoard, ...h.future.slice(0, MAX_HISTORY - 1)] : h.future,
      };
    });
  }, [activeBoard, activeBoardId]);

  const redo = useCallback(() => {
    setHistory((h) => {
      if (h.future.length === 0) return h;
      const nextBoard = h.future[0];
      const remaining = h.future.slice(1);
      setBoards((prevBoards) =>
        prevBoards.map((b) => (b.id === activeBoardId ? nextBoard : b))
      );
      return {
        past: activeBoard ? [...h.past.slice(-(MAX_HISTORY - 1)), activeBoard] : h.past,
        future: remaining,
      };
    });
  }, [activeBoard, activeBoardId]);

  const setViewport = useCallback(
    (updater: ViewportState | ((v: ViewportState) => ViewportState)) => {
      updateActiveBoard((board) => {
        const nextVp =
          typeof updater === 'function' ? updater(board.viewport) : updater;
        return { ...board, viewport: nextVp };
      }, false);
    },
    [updateActiveBoard]
  );

  const selectBoard = useCallback((boardId: string) => {
    setActiveBoardId(boardId);
    setHistory({ past: [], future: [] });
  }, []);

  const createNewBoard = useCallback(
    (name: string) => {
      const fresh = createBlankBoard(name.trim() || 'Untitled Workspace', activeTeam?.id);
      setBoards((prev) => [...prev, fresh]);
      setActiveBoardId(fresh.id);
      setHistory({ past: [], future: [] });
      pushToast('Created new workspace', fresh.name, 'success');
    },
    [activeTeam, pushToast]
  );

  const resetPresets = useCallback(() => {
    const presets = createInitialBoards();
    setBoards(presets);
    setActiveBoardId(presets[0].id);
    setSkills(INITIAL_SKILLS);
    setPersonas(INITIAL_PERSONAS);
    setTeams(INITIAL_TEAMS);
    setDevices(INITIAL_DEVICES);
    setHistory({ past: [], future: [] });
    pushToast('Workspaces reset', 'Restored Legal, Film, and Engineering presets & Library');
  }, [pushToast]);

  const toggleSimulation = useCallback(() => {
    updateActiveBoard(
      (b) => ({
        ...b,
        simulationRunning: !b.simulationRunning,
      }),
      false
    );
  }, [updateActiveBoard]);

  // Operator spatial annotations only (Sticky, Frame, Shared Memory)
  const addOperatorNodeAt = useCallback(
    (type: 'sticky' | 'frame' | 'memory', x: number, y: number): string => {
      const id = uid(type);
      const maxZ = Math.max(
        10,
        ...activeBoard.nodes.filter((n) => n.type !== 'frame').map((n) => n.zIndex)
      );

      let newNode: CanvasNode;
      if (type === 'frame') {
        const count = activeBoard.nodes.filter((n) => n.type === 'frame').length + 1;
        newNode = {
          id,
          type: 'frame',
          title: `Phase ${count} Zone`,
          phaseLabel: String(count).padStart(2, '0'),
          tone: 'neutral',
          createdBy: 'operator',
          x,
          y,
          width: 440,
          height: 480,
          zIndex: 1,
        } as FrameNode;
      } else if (type === 'memory') {
        newNode = {
          id,
          type: 'memory',
          title: 'Shared Team Memory',
          x,
          y,
          width: 356,
          height: 260,
          zIndex: maxZ + 1,
          entries: [
            {
              id: uid('mem'),
              category: 'Convention',
              text: 'Pin decisions or rules here so the Orchestrator and every team member honor them.',
              source: 'Operator',
              updatedAt: nowLabel(),
            },
          ],
        } as MemoryNode;
      } else {
        newNode = {
          id,
          type: 'sticky',
          color: 'butter',
          text: 'Double-click to leave a spatial note for your workspace…',
          author: 'Operator',
          x,
          y,
          width: 220,
          height: 132,
          zIndex: maxZ + 2,
        } as StickyNode;
      }

      updateActiveBoard((b) => ({
        ...b,
        nodes: [...b.nodes, newNode],
        updatedAt: nowLabel(),
      }));
      return id;
    },
    [activeBoard, updateActiveBoard]
  );

  // Dragging (Frames move enclosed nodes)
  const dragSnapshotRef = useRef<Board | null>(null);

  const beginNodeDrag = useCallback(() => {
    dragSnapshotRef.current = activeBoard;
  }, [activeBoard]);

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
            return {
              ...node,
              x: snap(orig.x + dx),
              y: snap(orig.y + dy),
            };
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
    }
  }, []);

  const resizeFrame = useCallback(
    (frameId: string, width: number, height: number) => {
      updateActiveBoard(
        (b) => ({
          ...b,
          nodes: b.nodes.map((n) =>
            n.id === frameId && n.type === 'frame'
              ? {
                  ...n,
                  width: Math.max(300, Math.round(width)),
                  height: Math.max(240, Math.round(height)),
                }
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
      updateActiveBoard(
        (b) => ({
          ...b,
          nodes: b.nodes.map((n) =>
            n.id === nodeId ? ({ ...n, ...patch } as CanvasNode) : n
          ),
          updatedAt: nowLabel(),
        }),
        record
      );
    },
    [updateActiveBoard]
  );

  const deleteNodes = useCallback(
    (ids: string[]) => {
      if (ids.length === 0) return;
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
    [updateActiveBoard, pushToast]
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
      updateActiveBoard((b) => {
        const clones: CanvasNode[] = [];
        for (const id of allowedIds) {
          const orig = b.nodes.find((n) => n.id === id);
          if (!orig) continue;
          const newId = uid(orig.type);
          created.push(newId);
          clones.push({
            ...orig,
            id: newId,
            x: orig.x + 36,
            y: orig.y + 36,
            zIndex: orig.type === 'frame' ? 1 : orig.zIndex + 1,
          });
        }
        return {
          ...b,
          nodes: [...b.nodes, ...clones],
          updatedAt: nowLabel(),
        };
      });
      return created;
    },
    [activeBoard.nodes, updateActiveBoard, pushToast]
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

  // OMNIPOTENT ORCHESTRATOR CHAT, THREADED Q&A & FULL WORKSPACE CONTROL
  const sendOrchestratorMessage = useCallback(
    (
      text: string,
      onFocusNode?: (nodeId: string) => void,
      options?: OrchestratorOptions
    ) => {
      const trimmed = text.trim();
      if (!trimmed) return;

      setOrchestratorThinking(true);
      window.setTimeout(() => {
        let targetFocus: string | undefined;
        let nextTeams: AgentTeam[] | undefined;
        let resultToast: { title: string; detail?: string; tone?: ToastMessage['tone'] } | undefined;

        updateActiveBoard((b) => {
          const res = processOrchestratorMessage(
            b,
            trimmed,
            teams,
            personas,
            skills,
            devices,
            options
          );
          targetFocus = res.focusNodeId;
          nextTeams = res.updatedTeams;
          resultToast = res.toast;
          return res.board;
        });

        if (nextTeams) setTeams(nextTeams);
        if (resultToast) pushToast(resultToast.title, resultToast.detail, resultToast.tone);

        setOrchestratorThinking(false);
        if (targetFocus && onFocusNode) {
          window.setTimeout(() => onFocusNode(targetFocus!), 80);
        }
      }, 420);
    },
    [teams, personas, skills, devices, updateActiveBoard, pushToast]
  );

  // CLOSE & REOPEN GOALS (KEEP LIVE BOARD SPOTLESS)
  const closeGoal = useCallback(
    (goalId: string) => {
      let archivedTitle = '';
      updateActiveBoard((b) => {
        const res = closeGoalOnBoard(b, goalId, activeTeam?.name ?? 'Active Team');
        if (res.archived) archivedTitle = res.archived.goal.title;
        return res.board;
      });
      if (archivedTitle) {
        pushToast(
          'Goal closed & archived',
          `"${archivedTitle}" moved to Workspace History`,
          'success'
        );
      }
    },
    [activeTeam?.name, updateActiveBoard, pushToast]
  );

  const reopenArchivedGoal = useCallback(
    (archivedId: string) => {
      updateActiveBoard((b) => reopenArchivedGoalOnBoard(b, archivedId));
      pushToast('Goal restored to canvas', 'Tasks and outputs reopened on board', 'success');
    },
    [updateActiveBoard, pushToast]
  );

  // Needs You Inbox Resolution
  const resolveInboxItem = useCallback(
    (
      itemId: string,
      resolution: string,
      actionType: 'approve' | 'deny' | 'answer',
      pinToMemory = false
    ) => {
      updateActiveBoard((b) => {
        const item = b.inboxItems.find((i) => i.id === itemId);
        if (!item) return b;

        const nextInbox = b.inboxItems.map((i) =>
          i.id === itemId ? { ...i, status: 'resolved' as const, resolution } : i
        );

        const nextNodes = b.nodes.map((node) => {
          if (node.id === item.nodeId && node.type === 'agent') {
            if (actionType === 'deny') {
              return {
                ...node,
                status: 'paused' as const,
                pendingGateId: undefined,
                logs: [...node.logs.slice(-3), `Gate denied: ${resolution}`],
              };
            }
            const nextSteps = node.steps.map((s, idx) =>
              idx === node.steps.findIndex((st) => !st.done) ? { ...s, done: true } : s
            );
            return {
              ...node,
              status: 'running' as const,
              pendingGateId: undefined,
              steps: nextSteps,
              logs: [
                ...node.logs.slice(-3),
                `Operator decided: ${resolution}`,
                'Continuing execution...',
              ],
            };
          }

          if (node.id === item.nodeId && node.type === 'diff') {
            return {
              ...node,
              reviewStatus:
                actionType === 'deny'
                  ? ('changes_requested' as const)
                  : ('approved' as const),
            };
          }

          if (pinToMemory && node.type === 'memory') {
            const newEntry: MemoryEntry = {
              id: uid('mem'),
              category: 'Decision',
              text: `${item.title}: ${resolution}`,
              source: 'Operator Decision',
              updatedAt: nowLabel(),
            };
            return { ...node, entries: [newEntry, ...node.entries] };
          }

          return node;
        });

        return {
          ...b,
          nodes: nextNodes,
          inboxItems: nextInbox,
          activities: [
            {
              id: uid('act'),
              actor: 'Operator',
              action:
                actionType === 'deny'
                  ? `blocked ${item.agentName}`
                  : actionType === 'answer'
                    ? `answered ${item.agentName}`
                    : `approved ${item.agentName}`,
              detail: resolution,
              nodeId: item.nodeId,
              timestamp: nowLabel(),
              kind: pinToMemory ? ('memory' as const) : ('gate' as const),
            },
            ...b.activities,
          ],
          updatedAt: nowLabel(),
        };
      });

      pushToast(
        actionType === 'deny' ? 'Action blocked' : 'Gate resolved',
        pinToMemory ? 'Pinned to Shared Team Memory' : resolution,
        actionType === 'deny' ? 'warning' : 'success'
      );
    },
    [updateActiveBoard, pushToast]
  );

  // Artifact / Diff Comments, Approve, Request Changes
  const addDiffComment = useCallback(
    (diffId: string, text: string, lineNumber?: number) => {
      const trimmed = text.trim();
      if (!trimmed) return;
      updateActiveBoard((b) => {
        const diff = b.nodes.find((n): n is DiffNode => n.id === diffId && n.type === 'diff');
        if (!diff) return b;
        return {
          ...b,
          nodes: b.nodes.map((n) =>
            n.id === diffId && n.type === 'diff'
              ? {
                  ...n,
                  comments: [
                    ...n.comments,
                    {
                      id: uid('cmt'),
                      lineNumber,
                      author: 'Operator',
                      text: trimmed,
                      createdAt: nowLabel(),
                      resolved: false,
                    },
                  ],
                }
              : n
          ),
          activities: [
            {
              id: uid('act'),
              actor: 'Operator',
              action: `commented on ${diff.filePath}`,
              detail: lineNumber ? `Line ${lineNumber}: ${trimmed}` : trimmed,
              nodeId: diffId,
              timestamp: nowLabel(),
              kind: 'diff',
            },
            ...b.activities,
          ],
          updatedAt: nowLabel(),
        };
      });
    },
    [updateActiveBoard]
  );

  const resolveDiffComment = useCallback(
    (diffId: string, commentId: string) => {
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          n.id === diffId && n.type === 'diff'
            ? {
                ...n,
                comments: n.comments.map((c) =>
                  c.id === commentId ? { ...c, resolved: !c.resolved } : c
                ),
              }
            : n
        ),
      }));
    },
    [updateActiveBoard]
  );

  const approveDiff = useCallback(
    (diffId: string) => {
      updateActiveBoard((b) => {
        const diff = b.nodes.find((n): n is DiffNode => n.id === diffId && n.type === 'diff');
        if (!diff) return b;
        return {
          ...b,
          nodes: b.nodes.map((n) =>
            n.id === diffId && n.type === 'diff'
              ? { ...n, reviewStatus: 'approved' }
              : n
          ),
          inboxItems: b.inboxItems.map((i) =>
            i.nodeId === diffId && i.status === 'open'
              ? { ...i, status: 'resolved', resolution: 'Approved on workspace' }
              : i
          ),
          activities: [
            {
              id: uid('act'),
              actor: 'Operator',
              action: `approved ${diff.filePath}`,
              detail: 'Unblocked downstream Orchestrator gates.',
              nodeId: diffId,
              timestamp: nowLabel(),
              kind: 'diff',
            },
            ...b.activities,
          ],
          updatedAt: nowLabel(),
        };
      });
      pushToast('Artifact approved', 'Downstream Orchestrator gates unblocked', 'success');
    },
    [updateActiveBoard, pushToast]
  );

  const requestDiffChanges = useCallback(
    (diffId: string, feedbackNote?: string) => {
      updateActiveBoard((b) => {
        const diff = b.nodes.find((n): n is DiffNode => n.id === diffId && n.type === 'diff');
        if (!diff) return b;
        const note =
          feedbackNote?.trim() || 'Address inline comments and tighten final draft.';

        return {
          ...b,
          nodes: b.nodes.map((n) => {
            if (n.id === diffId && n.type === 'diff') {
              const patchedLines = [
                ...n.lines.slice(0, -1),
                {
                  id: uid('dl'),
                  type: 'add' as const,
                  lineNumber: n.lines[n.lines.length - 1]?.lineNumber ?? 50,
                  content: `  [Revision queued per Operator feedback: ${note.slice(0, 52)}]`,
                },
                n.lines[n.lines.length - 1],
              ].filter(Boolean);

              return {
                ...n,
                reviewStatus: 'changes_requested',
                lines: patchedLines,
                comments: feedbackNote
                  ? [
                      ...n.comments,
                      {
                        id: uid('cmt'),
                        author: 'Operator',
                        text: note,
                        createdAt: nowLabel(),
                        resolved: false,
                      },
                    ]
                  : n.comments,
              };
            }
            if (diff.sourceAgentId && n.id === diff.sourceAgentId && n.type === 'agent') {
              return {
                ...n,
                status: 'revising',
                steps: [
                  ...n.steps,
                  {
                    id: uid('st'),
                    label: `Revise ${diff.filePath.split('/').pop()} per Operator review`,
                    done: false,
                  },
                ],
                logs: [...n.logs.slice(-2), `Revision requested: ${note}`],
              };
            }
            return n;
          }),
          activities: [
            {
              id: uid('act'),
              actor: 'Operator',
              action: `requested changes on ${diff.filePath}`,
              detail: `Orchestrator routed revision back to ${diff.authorAgent}`,
              nodeId: diffId,
              timestamp: nowLabel(),
              kind: 'diff',
            },
            ...b.activities,
          ],
          updatedAt: nowLabel(),
        };
      });
      pushToast('Changes requested', 'Orchestrator routed revision to owning member', 'warning');
    },
    [updateActiveBoard, pushToast]
  );

  // Shared Memory CRUD
  const addMemoryEntry = useCallback(
    (
      memoryNodeId: string | null,
      text: string,
      category: MemoryEntry['category'] = 'Decision'
    ) => {
      const trimmed = text.trim();
      if (!trimmed) return;
      updateActiveBoard((b) => {
        const targetMemory =
          (memoryNodeId && b.nodes.find((n) => n.id === memoryNodeId && n.type === 'memory')) ||
          b.nodes.find((n) => n.type === 'memory');

        const newEntry: MemoryEntry = {
          id: uid('mem'),
          category,
          text: trimmed,
          source: 'Operator',
          updatedAt: nowLabel(),
        };

        if (!targetMemory) {
          const freshMem: MemoryNode = {
            id: uid('memory'),
            type: 'memory',
            title: 'Shared Team Memory',
            x: 100,
            y: 100,
            width: 356,
            height: 260,
            zIndex: 12,
            entries: [newEntry],
          };
          return {
            ...b,
            nodes: [...b.nodes, freshMem],
            activities: [
              {
                id: uid('act'),
                actor: 'Operator',
                action: 'pinned entry to Shared Team Memory',
                detail: trimmed,
                nodeId: freshMem.id,
                timestamp: nowLabel(),
                kind: 'memory',
              },
              ...b.activities,
            ],
          };
        }

        return {
          ...b,
          nodes: b.nodes.map((n) =>
            n.id === targetMemory.id && n.type === 'memory'
              ? { ...n, entries: [newEntry, ...n.entries] }
              : n
          ),
          activities: [
            {
              id: uid('act'),
              actor: 'Operator',
              action: 'pinned entry to Shared Team Memory',
              detail: trimmed,
              nodeId: targetMemory.id,
              timestamp: nowLabel(),
              kind: 'memory',
            },
            ...b.activities,
          ],
          updatedAt: nowLabel(),
        };
      });
      pushToast('Pinned to Shared Memory', trimmed);
    },
    [updateActiveBoard, pushToast]
  );

  const removeMemoryEntry = useCallback(
    (memoryNodeId: string, entryId: string) => {
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          n.id === memoryNodeId && n.type === 'memory'
            ? { ...n, entries: n.entries.filter((e) => e.id !== entryId) }
            : n
        ),
      }));
    },
    [updateActiveBoard]
  );

  const setStickyColor = useCallback(
    (ids: string[], color: StickyColor) => {
      const idSet = new Set(ids);
      updateActiveBoard((b) => ({
        ...b,
        nodes: b.nodes.map((n) =>
          idSet.has(n.id) && n.type === 'sticky' ? { ...n, color } : n
        ),
      }));
    },
    [updateActiveBoard]
  );

  // LIBRARY SKILLS CRUD
  const saveSkill = useCallback(
    (skill: Omit<Skill, 'id'> & { id?: string }) => {
      if (skill.id) {
        setSkills((prev) => prev.map((s) => (s.id === skill.id ? (skill as Skill) : s)));
        pushToast('Library skill updated', skill.name, 'success');
      } else {
        const created: Skill = { ...skill, id: uid('skill') };
        setSkills((prev) => [created, ...prev]);
        pushToast('Library skill created', created.name, 'success');
      }
    },
    [pushToast]
  );

  const toggleSkillEnabled = useCallback((skillId: string) => {
    setSkills((prev) =>
      prev.map((s) => (s.id === skillId ? { ...s, enabled: !s.enabled } : s))
    );
  }, []);

  const deleteSkill = useCallback(
    (skillId: string) => {
      setSkills((prev) => prev.filter((s) => s.id !== skillId));
      setTeams((prev) =>
        prev.map((t) => ({
          ...t,
          members: t.members.map((m) => ({
            ...m,
            skillIds: m.skillIds.filter((id) => id !== skillId),
          })),
        }))
      );
      pushToast('Skill removed from Library');
    },
    [pushToast]
  );

  // LIBRARY PERSONAS CRUD
  const savePersona = useCallback(
    (persona: Omit<PersonaProfile, 'id'> & { id?: string }) => {
      if (persona.id) {
        setPersonas((prev) =>
          prev.map((p) => (p.id === persona.id ? (persona as PersonaProfile) : p))
        );
        pushToast('Library persona updated', persona.name, 'success');
      } else {
        const created: PersonaProfile = { ...persona, id: uid('persona') };
        setPersonas((prev) => [created, ...prev]);
        pushToast('Library persona created', `${created.name} (${created.domain})`, 'success');
      }
    },
    [pushToast]
  );

  const deletePersona = useCallback(
    (personaId: string) => {
      if (personas.length <= 1) {
        pushToast('Keep at least one persona', 'Library needs at least one behavioral template', 'warning');
        return;
      }
      setPersonas((prev) => prev.filter((p) => p.id !== personaId));
      setTeams((prev) =>
        prev.map((t) => ({
          ...t,
          members: t.members.map((m) =>
            m.personaId === personaId ? { ...m, personaId: undefined } : m
          ),
        }))
      );
      pushToast('Persona removed from Library');
    },
    [personas.length, pushToast]
  );

  // TEAMS & MEMBERS CRUD + ACTIVATION
  const activateTeamOnBoard = useCallback(
    (teamId: string, explicitTeam?: AgentTeam) => {
      const targetTeam = explicitTeam ?? teams.find((t) => t.id === teamId);
      if (!targetTeam) return;

      updateActiveBoard((b) => {
        const guardrailEntries: MemoryEntry[] = targetTeam.guardrails.map((g) => ({
          id: uid('mem'),
          category: 'Constraint',
          text: g,
          source: targetTeam.name,
          updatedAt: nowLabel(),
        }));

        const nextNodes = b.nodes.map((n) => {
          if (n.type !== 'memory') return n;
          const existingTexts = new Set(n.entries.map((e) => e.text));
          const uniqueNew = guardrailEntries.filter((e) => !existingTexts.has(e.text));
          return { ...n, entries: [...uniqueNew, ...n.entries] };
        });

        const memberSummary = targetTeam.members
          .map((m) => `${m.name} (${m.role} · ${m.cliRuntime}/${m.effortLevel})`)
          .join(', ');

        return {
          ...b,
          activeTeamId: targetTeam.id,
          nodes: nextNodes,
          activities: [
            {
              id: uid('act'),
              actor: 'Orchestrator',
              action: `activated team "${targetTeam.name}"`,
              detail: memberSummary || 'Custom team',
              timestamp: nowLabel(),
              kind: 'system',
            },
            ...b.activities,
          ],
          chatMessages: [
            ...b.chatMessages,
            {
              id: uid('chat'),
              sender: 'orchestrator',
              intentTag: 'Team',
              timestamp: nowLabel(),
              text: `Activated "${targetTeam.name}" (${targetTeam.domain}). Roster: ${memberSummary}. Guardrails synced to Shared Memory.`,
            },
          ],
          updatedAt: nowLabel(),
        };
      });
      pushToast('Active team updated', targetTeam.name, 'success');
    },
    [teams, updateActiveBoard, pushToast]
  );

  const saveTeam = useCallback(
    (team: Omit<AgentTeam, 'id'> & { id?: string }, activateImmediately = false) => {
      if (team.id) {
        const updated = team as AgentTeam;
        setTeams((prev) => prev.map((t) => (t.id === updated.id ? updated : t)));
        if (activateImmediately) activateTeamOnBoard(updated.id, updated);
        else pushToast('Team saved', `${updated.name} · ${updated.members.length} members`, 'success');
      } else {
        const created: AgentTeam = { ...team, id: uid('team') };
        setTeams((prev) => [created, ...prev]);
        if (activateImmediately) activateTeamOnBoard(created.id, created);
        else pushToast('Team created', `${created.name} · ${created.members.length} members`, 'success');
      }
    },
    [activateTeamOnBoard, pushToast]
  );

  const deleteTeam = useCallback(
    (teamId: string) => {
      if (teams.length <= 1) {
        pushToast('Keep at least one team', 'Workspace requires an active team', 'warning');
        return;
      }
      setTeams((prev) => prev.filter((t) => t.id !== teamId));
      pushToast('Team deleted');
    },
    [teams.length, pushToast]
  );

  // CLIENT DEVICES & WORKSPACE FOLDER MOUNTING
  const pairDevice = useCallback(
    (device: Omit<ClientDevice, 'id' | 'lastSeen'>) => {
      const created: ClientDevice = {
        ...device,
        id: uid('dev'),
        lastSeen: 'Connected now',
      };
      setDevices((prev) => [created, ...prev]);
      pushToast('Client device paired', `${created.name} · ${created.installedClis.length} CLIs detected`, 'success');
      return created.id;
    },
    [pushToast]
  );

  const toggleDeviceStatus = useCallback((deviceId: string) => {
    setDevices((prev) =>
      prev.map((d) => {
        if (d.id !== deviceId) return d;
        const nextStatus = d.status === 'offline' ? 'online' : 'offline';
        return {
          ...d,
          status: nextStatus,
          lastSeen: nextStatus === 'online' ? 'Connected now' : 'Disconnected',
        };
      })
    );
  }, []);

  const addDeviceDirectory = useCallback(
    (deviceId: string, dir: Omit<DeviceDirectory, 'id'>) => {
      const newDir: DeviceDirectory = { ...dir, id: uid('dir') };
      setDevices((prev) =>
        prev.map((d) =>
          d.id === deviceId ? { ...d, directories: [...d.directories, newDir] } : d
        )
      );
      pushToast('Folder indexed', dir.path);
    },
    [pushToast]
  );

  const removeDevice = useCallback(
    (deviceId: string) => {
      setDevices((prev) => prev.filter((d) => d.id !== deviceId));
      setBoards((prev) =>
        prev.map((b) => ({
          ...b,
          mountedDirectories: (b.mountedDirectories ?? []).filter(
            (m) => m.deviceId !== deviceId
          ),
        }))
      );
      pushToast('Client device unpaired');
    },
    [pushToast]
  );

  const toggleMountDirectoryOnBoard = useCallback(
    (deviceId: string, directoryId: string) => {
      const dev = devices.find((d) => d.id === deviceId);
      const dir = dev?.directories.find((d) => d.id === directoryId);
      if (!dev || !dir) return;

      let mountedNow = false;
      updateActiveBoard((b) => {
        const list = b.mountedDirectories ?? [];
        const exists = list.some(
          (m) => m.deviceId === deviceId && m.directoryId === directoryId
        );
        mountedNow = !exists;
        const nextMounted = exists
          ? list.filter((m) => !(m.deviceId === deviceId && m.directoryId === directoryId))
          : [...list, { deviceId, directoryId }];

        return {
          ...b,
          mountedDirectories: nextMounted,
          activities: [
            {
              id: uid('act'),
              actor: 'Operator',
              action: exists ? `unmounted ${dir.repoName}` : `mounted ${dir.repoName} from ${dev.name}`,
              detail: `${dir.path} (${dev.installedClis.join(', ')})`,
              timestamp: nowLabel(),
              kind: 'system',
            },
            ...b.activities,
          ],
          chatMessages: exists
            ? b.chatMessages
            : [
                ...b.chatMessages,
                {
                  id: uid('chat'),
                  sender: 'orchestrator',
                  intentTag: 'Device',
                  timestamp: nowLabel(),
                  text: `Mounted ${dir.path} from ${dev.name}. Your team members can now operate directly on ${dir.repoName} using ${dev.installedClis.join(', ')}.`,
                },
              ],
          updatedAt: nowLabel(),
        };
      });
      pushToast(
        mountedNow ? 'Folder mounted in workspace' : 'Folder unmounted',
        `${dev.name} · ${dir.path}`,
        mountedNow ? 'success' : 'default'
      );
    },
    [devices, updateActiveBoard, pushToast]
  );

  const tidyLayout = useCallback(() => {
    updateActiveBoard((b) => autoTidyBoard(b));
    pushToast('Workspace auto-tidied', 'Aligned frames, agent pods, and output cards');
  }, [updateActiveBoard, pushToast]);

  // Full Snapshot Export / Import
  const exportBoardJson = useCallback(() => {
    const bundle = {
      schemaVersion: 4,
      board: activeBoard,
      devices,
      teams,
      personas,
      skills,
    };
    const blob = new Blob([JSON.stringify(bundle, null, 2)], {
      type: 'application/json',
    });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${activeBoard.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.reef.json`;
    a.click();
    URL.revokeObjectURL(url);
    pushToast('Exported workspace snapshot', a.download, 'success');
  }, [activeBoard, devices, teams, personas, skills, pushToast]);

  const importBoardJson = useCallback(
    (file: File) => {
      const reader = new FileReader();
      reader.onload = () => {
        try {
          const parsed = JSON.parse(String(reader.result));
          const boardData = parsed.board ?? parsed;
          if (!boardData || !Array.isArray(boardData.nodes) || !Array.isArray(boardData.edges)) {
            throw new Error('Invalid Reef workspace JSON.');
          }
          if (Array.isArray(parsed.skills) && parsed.skills.length > 0) setSkills(parsed.skills);
          if (Array.isArray(parsed.personas) && parsed.personas.length > 0)
            setPersonas(parsed.personas);
          if (
            Array.isArray(parsed.teams) &&
            parsed.teams.length > 0 &&
            Array.isArray(parsed.teams[0].members)
          ) {
            setTeams(parsed.teams);
          }
          if (Array.isArray(parsed.devices) && parsed.devices.length > 0) setDevices(parsed.devices);

          const imported: Board = {
            ...boardData,
            id: uid('board-imp'),
            activeTeamId: boardData.activeTeamId || teams[0]?.id || 'team-moot-court',
            mountedDirectories: Array.isArray(boardData.mountedDirectories)
              ? boardData.mountedDirectories
              : [],
            chatMessages: Array.isArray(boardData.chatMessages) ? boardData.chatMessages : [],
            updatedAt: nowLabel(),
          };
          setBoards((prev) => [...prev, imported]);
          setActiveBoardId(imported.id);
          setHistory({ past: [], future: [] });
          pushToast('Workspace imported', imported.name, 'success');
        } catch (err) {
          pushToast(
            'Import failed',
            err instanceof Error ? err.message : 'Could not parse JSON file',
            'warning'
          );
        }
      };
      reader.readAsText(file);
    },
    [teams, pushToast]
  );

  return {
    boards,
    activeBoard,
    skills,
    personas,
    teams,
    devices,
    activeTeam,
    orchestratorThinking,
    theme,
    toasts,
    canUndo: history.past.length > 0,
    canRedo: history.future.length > 0,
    toggleTheme,
    dismissToast,
    selectBoard,
    createNewBoard,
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
