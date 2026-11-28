import assert from 'node:assert/strict';
import { beforeEach, describe, it, mock } from 'node:test';
import { connectWorkspaceWS, type BrowserWSEvent } from './api';

// Run with: node --import jiti/register --test src/lib/api.ws.test.ts

class FakeSocket {
  static all: FakeSocket[] = [];
  url: string;
  closed = false;
  onmessage: ((e: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  constructor(url: string) {
    this.url = url;
    FakeSocket.all.push(this);
  }
  close() {
    this.closed = true;
  }
  emit(ev: Partial<BrowserWSEvent>) {
    this.onmessage?.({ data: JSON.stringify(ev) });
  }
}

const g = globalThis as Record<string, unknown>;
g.WebSocket = FakeSocket;
g.window = {
  location: { protocol: 'http:', host: 'hub.test' },
  setTimeout: (fn: () => void, ms: number) => setTimeout(fn, ms),
  clearTimeout: (id: number) => clearTimeout(id),
};

describe('connectWorkspaceWS', () => {
  beforeEach(() => {
    FakeSocket.all = [];
    mock.timers.reset();
    mock.timers.enable({ apis: ['setTimeout'] });
  });

  it('subscribes to the workspace-scoped URL', () => {
    const stop = connectWorkspaceWS('ws a', () => {});
    assert.equal(FakeSocket.all[0].url, 'ws://hub.test/ws/workspaces/ws%20a');
    stop();
  });

  it('drops events stamped for another workspace', () => {
    const got: string[] = [];
    const stop = connectWorkspaceWS('ws-a', (ev) => got.push(ev.type));
    const s = FakeSocket.all[0];
    s.emit({ type: 'OWN', workspaceId: 'ws-a' });
    s.emit({ type: 'FOREIGN', workspaceId: 'ws-b' });
    s.emit({ type: 'UNSTAMPED' });
    s.onmessage?.({ data: '{not json' });
    assert.deepEqual(got, ['OWN', 'UNSTAMPED']);
    stop();
  });

  it('teardown closes the socket and silences late events', () => {
    const got: string[] = [];
    const stop = connectWorkspaceWS('ws-a', (ev) => got.push(ev.type));
    const s = FakeSocket.all[0];
    const late = s.onmessage;
    stop();
    assert.equal(s.closed, true);
    assert.equal(s.onmessage, null);
    late?.({ data: JSON.stringify({ type: 'LATE', workspaceId: 'ws-a' }) });
    assert.deepEqual(got, []);
  });

  it('no reconnect after teardown even if close fires', () => {
    const stop = connectWorkspaceWS('ws-a', () => {});
    const s = FakeSocket.all[0];
    const onclose = s.onclose;
    stop();
    onclose?.();
    mock.timers.tick(10_000);
    assert.equal(FakeSocket.all.length, 1);
  });

  it('teardown cancels a pending reconnect', () => {
    const stop = connectWorkspaceWS('ws-a', () => {});
    FakeSocket.all[0].onclose?.();
    stop();
    mock.timers.tick(10_000);
    assert.equal(FakeSocket.all.length, 1);
  });

  it('reconnects to the same workspace after an unexpected close', () => {
    const got: string[] = [];
    const stop = connectWorkspaceWS('ws-a', (ev) => got.push(ev.type));
    const first = FakeSocket.all[0];
    first.onclose?.();
    mock.timers.tick(2500);
    assert.equal(FakeSocket.all.length, 2);
    const second = FakeSocket.all[1];
    assert.equal(second.url, first.url);
    // The old socket can no longer deliver events once replaced.
    first.emit({ type: 'STALE', workspaceId: 'ws-a' });
    second.emit({ type: 'FRESH', workspaceId: 'ws-a' });
    assert.deepEqual(got, ['FRESH']);
    stop();
  });

  it('switching workspaces: old subscription is fully isolated from the new one', () => {
    const gotA: string[] = [];
    const gotB: string[] = [];
    const stopA = connectWorkspaceWS('ws-a', (ev) => gotA.push(ev.type));
    const sockA = FakeSocket.all[0];
    const lateA = sockA.onmessage;
    stopA();
    const stopB = connectWorkspaceWS('ws-b', (ev) => gotB.push(ev.type));
    const sockB = FakeSocket.all[1];
    lateA?.({ data: JSON.stringify({ type: 'A_LATE', workspaceId: 'ws-a' }) });
    sockB.emit({ type: 'A_ON_B', workspaceId: 'ws-a' });
    sockB.emit({ type: 'B_OK', workspaceId: 'ws-b' });
    assert.deepEqual(gotA, []);
    assert.deepEqual(gotB, ['B_OK']);
    stopB();
  });
});
