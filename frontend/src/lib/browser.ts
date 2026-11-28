import type { AgentNode, HandoffKind } from '../types/board';

export const HANDOFF_KINDS: Record<HandoffKind, string> = {
  auth: 'Sign-in',
  captcha: 'CAPTCHA',
  '2fa': 'Two-factor code',
  payment: 'Payment',
  confirmation: 'Confirmation',
  ambiguous_ui: 'Unclear page',
  destructive_action: 'Destructive action',
  other: 'Needs a human',
};

export function handoffLabel(kind?: HandoffKind): string {
  return (kind && HANDOFF_KINDS[kind]) || HANDOFF_KINDS.other;
}

// The open (not yet handed back / declined) handoff on a pod, if any.
export function openHandoff(agent: AgentNode) {
  const h = agent.browser?.handoff;
  return h && (h.status === 'pending' || h.status === 'human_active') ? h : undefined;
}

// Relay protocol (client -> hub), sent as JSON text frames while the Operator controls the page.
export type BrowserInput =
  | { type: 'mouse'; action: 'move' | 'down' | 'up'; x: number; y: number; button: number }
  | { type: 'wheel'; x: number; y: number; dx: number; dy: number }
  | { type: 'key'; action: 'down' | 'up'; key: string; code: string; shift: boolean; ctrl: boolean; alt: boolean; meta: boolean };

// Map a pointer position inside the rendered frame to page pixels.
export function toPagePoint(
  clientX: number,
  clientY: number,
  rect: { left: number; top: number; width: number; height: number },
  page: { width: number; height: number }
): { x: number; y: number } {
  if (rect.width <= 0 || rect.height <= 0) return { x: 0, y: 0 };
  const x = ((clientX - rect.left) / rect.width) * page.width;
  const y = ((clientY - rect.top) / rect.height) * page.height;
  return {
    x: Math.round(Math.min(Math.max(x, 0), page.width)),
    y: Math.round(Math.min(Math.max(y, 0), page.height)),
  };
}

export interface BrowserStreamHandlers {
  onFrame: (jpegBase64: string) => void;
  onOpen?: () => void;
  onClose?: () => void;
}

// Live screencast socket: server sends {type:'frame', data:<base64 jpeg>}; client sends BrowserInput.
// Reconnects while open. Returns { send, close }.
export function openBrowserStream(workspaceId: string, podId: string, h: BrowserStreamHandlers) {
  let closed = false;
  let ws: WebSocket | null = null;
  let timer: number | undefined;

  const connect = () => {
    if (closed) return;
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = `${proto}//${window.location.host}/ws/workspaces/${encodeURIComponent(workspaceId)}/browser/${encodeURIComponent(podId)}`;
    const socket = new WebSocket(url);
    ws = socket;
    socket.onopen = () => !closed && ws === socket && h.onOpen?.();
    socket.onmessage = (evt) => {
      if (closed || ws !== socket) return;
      try {
        const msg = JSON.parse(String(evt.data)) as { type?: string; data?: string };
        if (msg.type === 'frame' && typeof msg.data === 'string') h.onFrame(msg.data);
      } catch {
        // ignore malformed frames
      }
    };
    socket.onclose = () => {
      if (closed || ws !== socket) return;
      h.onClose?.();
      timer = window.setTimeout(connect, 2000);
    };
    socket.onerror = () => socket.close();
  };
  connect();

  return {
    send: (input: BrowserInput) => {
      if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(input));
    },
    close: () => {
      closed = true;
      if (timer !== undefined) window.clearTimeout(timer);
      if (ws) {
        const stale = ws;
        ws = null;
        stale.onopen = stale.onmessage = stale.onclose = stale.onerror = null;
        stale.close();
      }
    },
  };
}
