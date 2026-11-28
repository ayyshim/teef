import type { BrowserInput, BrowserSession } from '../../types/browser';
import type { BrowserClient } from './client';
import { browserStore, parseSession } from './store';

const MOVE_INTERVAL_MS = 33;

// Binds a client to one pod. Input is only relayed while the operator holds control,
// and mouse moves are throttled so a fast drag does not flood the relay.
export function createBrowserController(
  client: BrowserClient,
  podId: string,
  onError: (message: string) => void,
  now: () => number = Date.now
) {
  let lastMove = 0;
  const fail = (e: unknown) => onError(e instanceof Error ? e.message : 'Browser request failed');

  const apply = (raw: unknown) => {
    const s = parseSession(raw);
    if (s) browserStore.upsertSession(s);
  };

  return {
    async takeover() {
      try {
        apply(await client.takeover(podId));
      } catch (e) {
        fail(e);
      }
    },
    async handBack() {
      try {
        apply(await client.handBack(podId));
      } catch (e) {
        fail(e);
      }
    },
    send(session: BrowserSession | undefined, input: BrowserInput) {
      if (session?.state !== 'operator_active') return;
      if (input.kind === 'mouse' && input.action === 'move') {
        const t = now();
        if (t - lastMove < MOVE_INTERVAL_MS) return;
        lastMove = t;
      }
      client.sendInput(podId, input).catch(fail);
    },
  };
}
