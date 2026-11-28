// Native browser session types. Stub shapes — align with backend/API_CONTRACT.md once it lands.

export type BrowserSessionState =
  | 'starting'
  | 'agent_active'
  | 'awaiting_operator'
  | 'operator_active'
  | 'closed'
  | 'error';

export type BrowserController = 'agent' | 'operator' | 'none';

export interface BrowserSession {
  podId: string;
  state: BrowserSessionState;
  url: string;
  title?: string;
  // Agent's reason for pausing (auth wall, captcha, 2FA...). Set while awaiting_operator.
  reason?: string;
  error?: string;
  viewportWidth: number;
  viewportHeight: number;
  updatedAt?: string;
}

export interface BrowserFrame {
  podId: string;
  // Base64 JPEG/PNG (no data: prefix).
  data: string;
  mime?: 'image/jpeg' | 'image/png';
  width?: number;
  height?: number;
}

export type MouseButton = 'left' | 'middle' | 'right';

export type BrowserInput =
  | { kind: 'mouse'; action: 'move' | 'down' | 'up'; x: number; y: number; button?: MouseButton }
  | { kind: 'scroll'; x: number; y: number; deltaX: number; deltaY: number }
  | {
      kind: 'key';
      action: 'down' | 'up';
      key: string;
      code: string;
      text?: string;
      shift?: boolean;
      ctrl?: boolean;
      alt?: boolean;
      meta?: boolean;
    };
