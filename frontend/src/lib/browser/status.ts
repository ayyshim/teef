import type { BrowserController, BrowserSession } from '../../types/browser';

export type BrowserTone = 'agent' | 'operator' | 'attention' | 'idle' | 'error';

export interface BrowserStatus {
  controller: BrowserController;
  tone: BrowserTone;
  label: string;
  canTakeOver: boolean;
  canHandBack: boolean;
  live: boolean;
}

export function describeSession(s: BrowserSession): BrowserStatus {
  switch (s.state) {
    case 'starting':
      return { controller: 'none', tone: 'idle', label: 'Starting browser…', canTakeOver: false, canHandBack: false, live: false };
    case 'agent_active':
      return { controller: 'agent', tone: 'agent', label: 'Agent in control', canTakeOver: true, canHandBack: false, live: true };
    case 'awaiting_operator':
      return { controller: 'agent', tone: 'attention', label: 'Agent needs you', canTakeOver: true, canHandBack: false, live: true };
    case 'operator_active':
      return { controller: 'operator', tone: 'operator', label: 'You are in control', canTakeOver: false, canHandBack: true, live: true };
    case 'error':
      return { controller: 'none', tone: 'error', label: 'Browser error', canTakeOver: false, canHandBack: false, live: false };
    default:
      return { controller: 'none', tone: 'idle', label: 'Session closed', canTakeOver: false, canHandBack: false, live: false };
  }
}
