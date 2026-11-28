import { useSyncExternalStore } from 'react';
import type { BrowserFrame, BrowserSession, BrowserSessionState } from '../../types/browser';

// Tiny external store keyed by podId. Frames arrive many times per second, so they
// live here instead of in the board state to avoid re-rendering the whole canvas.
export interface BrowserSnapshot {
  sessions: Record<string, BrowserSession>;
  frames: Record<string, BrowserFrame>;
}

let snapshot: BrowserSnapshot = { sessions: {}, frames: {} };
const listeners = new Set<() => void>();

function emit(next: BrowserSnapshot) {
  snapshot = next;
  listeners.forEach((l) => l());
}

export const browserStore = {
  get: () => snapshot,
  subscribe(l: () => void) {
    listeners.add(l);
    return () => {
      listeners.delete(l);
    };
  },
  upsertSession(s: BrowserSession) {
    emit({ ...snapshot, sessions: { ...snapshot.sessions, [s.podId]: s } });
  },
  setFrame(f: BrowserFrame) {
    emit({ ...snapshot, frames: { ...snapshot.frames, [f.podId]: f } });
  },
  reset() {
    emit({ sessions: {}, frames: {} });
  },
};

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null;

const STATES: BrowserSessionState[] = [
  'starting',
  'agent_active',
  'awaiting_operator',
  'operator_active',
  'closed',
  'error',
];

// Validate and normalise external payloads at the boundary.
export function parseSession(raw: unknown): BrowserSession | null {
  if (!isObj(raw) || typeof raw.podId !== 'string' || !raw.podId) return null;
  const state = STATES.includes(raw.state as BrowserSessionState)
    ? (raw.state as BrowserSessionState)
    : 'error';
  const num = (v: unknown, d: number) => (typeof v === 'number' && v > 0 ? v : d);
  return {
    podId: raw.podId,
    state,
    url: typeof raw.url === 'string' ? raw.url : '',
    title: typeof raw.title === 'string' ? raw.title : undefined,
    reason: typeof raw.reason === 'string' ? raw.reason : undefined,
    error: typeof raw.error === 'string' ? raw.error : undefined,
    viewportWidth: num(raw.viewportWidth, 1280),
    viewportHeight: num(raw.viewportHeight, 800),
    updatedAt: typeof raw.updatedAt === 'string' ? raw.updatedAt : undefined,
  };
}

export function parseFrame(raw: unknown): BrowserFrame | null {
  if (!isObj(raw) || typeof raw.podId !== 'string' || typeof raw.data !== 'string' || !raw.data) {
    return null;
  }
  return {
    podId: raw.podId,
    data: raw.data,
    mime: raw.mime === 'image/png' ? 'image/png' : 'image/jpeg',
    width: typeof raw.width === 'number' ? raw.width : undefined,
    height: typeof raw.height === 'number' ? raw.height : undefined,
  };
}

// Returns the session when the event moved it into awaiting_operator, for notifications.
export function applyBrowserEvent(type: string, payload: unknown): BrowserSession | null {
  if (type === 'BROWSER_FRAME') {
    const f = parseFrame(payload);
    if (f) browserStore.setFrame(f);
    return null;
  }
  if (type === 'BROWSER_SESSION') {
    const s = parseSession(payload);
    if (!s) return null;
    const prev = snapshot.sessions[s.podId];
    browserStore.upsertSession(s);
    if (s.state === 'awaiting_operator' && prev?.state !== 'awaiting_operator') return s;
  }
  return null;
}

export function useBrowserSession(podId: string) {
  const snap = useSyncExternalStore(browserStore.subscribe, browserStore.get);
  return { session: snap.sessions[podId], frame: snap.frames[podId] };
}

export function useBrowserSessions() {
  return useSyncExternalStore(browserStore.subscribe, browserStore.get).sessions;
}
