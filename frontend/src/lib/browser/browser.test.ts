import assert from 'node:assert/strict';
import { beforeEach, describe, it } from 'node:test';
import type { BrowserInput, BrowserSession } from '../../types/browser';
import type { BrowserClient } from './client';
import { createBrowserClient } from './client';
import { createBrowserController } from './controller';
import { toViewportPoint } from './input';
import { describeSession } from './status';
import { applyBrowserEvent, browserStore, parseFrame, parseSession } from './store';

// Run with: node --import jiti/register --test src/lib/browser/browser.test.ts

const session = (over: Partial<BrowserSession> = {}): BrowserSession => ({
  podId: 'pod-1',
  state: 'agent_active',
  url: 'https://example.com',
  viewportWidth: 1280,
  viewportHeight: 800,
  ...over,
});

describe('describeSession', () => {
  it('reports who is in control for each state', () => {
    assert.equal(describeSession(session({ state: 'agent_active' })).controller, 'agent');
    assert.equal(describeSession(session({ state: 'awaiting_operator' })).tone, 'attention');
    assert.equal(describeSession(session({ state: 'operator_active' })).controller, 'operator');
    assert.equal(describeSession(session({ state: 'closed' })).controller, 'none');
  });

  it('offers take over to the agent states and hand back to the operator only', () => {
    assert.equal(describeSession(session({ state: 'agent_active' })).canTakeOver, true);
    assert.equal(describeSession(session({ state: 'awaiting_operator' })).canTakeOver, true);
    assert.equal(describeSession(session({ state: 'operator_active' })).canTakeOver, false);
    assert.equal(describeSession(session({ state: 'operator_active' })).canHandBack, true);
    assert.equal(describeSession(session({ state: 'error' })).canHandBack, false);
  });
});

describe('payload parsing', () => {
  it('rejects malformed sessions and frames', () => {
    assert.equal(parseSession(null), null);
    assert.equal(parseSession({ state: 'agent_active' }), null);
    assert.equal(parseFrame({ podId: 'p' }), null);
  });

  it('normalises unknown states to error and defaults the viewport', () => {
    const s = parseSession({ podId: 'p', state: 'weird' });
    assert.equal(s?.state, 'error');
    assert.equal(s?.viewportWidth, 1280);
    assert.equal(s?.url, '');
  });
});

describe('applyBrowserEvent', () => {
  beforeEach(() => browserStore.reset());

  it('stores sessions and frames by pod', () => {
    applyBrowserEvent('BROWSER_SESSION', session());
    applyBrowserEvent('BROWSER_FRAME', { podId: 'pod-1', data: 'abc' });
    assert.equal(browserStore.get().sessions['pod-1'].url, 'https://example.com');
    assert.equal(browserStore.get().frames['pod-1'].data, 'abc');
  });

  it('flags the transition into awaiting_operator exactly once', () => {
    const wall = session({ state: 'awaiting_operator', reason: 'Login required' });
    assert.equal(applyBrowserEvent('BROWSER_SESSION', session())?.podId, undefined);
    assert.equal(applyBrowserEvent('BROWSER_SESSION', wall)?.reason, 'Login required');
    assert.equal(applyBrowserEvent('BROWSER_SESSION', wall), null);
  });
});

describe('toViewportPoint', () => {
  const rect = { left: 100, top: 50, width: 640, height: 400 };
  it('scales into remote viewport pixels and clamps to the frame', () => {
    assert.deepEqual(toViewportPoint(420, 250, rect, { width: 1280, height: 800 }), { x: 640, y: 400 });
    assert.deepEqual(toViewportPoint(0, 9999, rect, { width: 1280, height: 800 }), { x: 0, y: 800 });
  });
});

function fakeClient() {
  const calls: string[] = [];
  const inputs: BrowserInput[] = [];
  const client: BrowserClient = {
    list: async () => [],
    takeover: async (id) => {
      calls.push(`takeover:${id}`);
      return session({ state: 'operator_active' });
    },
    handBack: async (id) => {
      calls.push(`handback:${id}`);
      return session({ state: 'agent_active' });
    },
    sendInput: async (_id, input) => {
      inputs.push(input);
    },
  };
  return { client, calls, inputs };
}

describe('browser controller', () => {
  beforeEach(() => browserStore.reset());

  it('takeover switches the session to operator mode', async () => {
    const { client, calls } = fakeClient();
    const ctl = createBrowserController(client, 'pod-1', () => undefined);
    await ctl.takeover();
    assert.deepEqual(calls, ['takeover:pod-1']);
    assert.equal(browserStore.get().sessions['pod-1'].state, 'operator_active');
  });

  it('handBack returns control to the agent', async () => {
    const { client, calls } = fakeClient();
    const ctl = createBrowserController(client, 'pod-1', () => undefined);
    await ctl.takeover();
    await ctl.handBack();
    assert.deepEqual(calls, ['takeover:pod-1', 'handback:pod-1']);
    assert.equal(browserStore.get().sessions['pod-1'].state, 'agent_active');
  });

  it('reports request failures instead of throwing', async () => {
    const { client } = fakeClient();
    client.takeover = async () => {
      throw new Error('session busy');
    };
    const errors: string[] = [];
    await createBrowserController(client, 'pod-1', (m) => errors.push(m)).takeover();
    assert.deepEqual(errors, ['session busy']);
  });

  it('relays input only while the operator is in control', () => {
    const { client, inputs } = fakeClient();
    const ctl = createBrowserController(client, 'pod-1', () => undefined);
    const click: BrowserInput = { kind: 'mouse', action: 'down', x: 1, y: 2, button: 'left' };
    ctl.send(session({ state: 'agent_active' }), click);
    ctl.send(undefined, click);
    assert.equal(inputs.length, 0);
    ctl.send(session({ state: 'operator_active' }), click);
    assert.deepEqual(inputs, [click]);
  });

  it('throttles mouse moves but never drops clicks or keys', () => {
    const { client, inputs } = fakeClient();
    let t = 1000;
    const ctl = createBrowserController(client, 'pod-1', () => undefined, () => t);
    const op = session({ state: 'operator_active' });
    const move: BrowserInput = { kind: 'mouse', action: 'move', x: 1, y: 1 };
    ctl.send(op, move);
    t += 5;
    ctl.send(op, move);
    ctl.send(op, { kind: 'key', action: 'down', key: 'a', code: 'KeyA' });
    t += 40;
    ctl.send(op, move);
    assert.equal(inputs.filter((i) => i.kind === 'mouse').length, 2);
    assert.equal(inputs.filter((i) => i.kind === 'key').length, 1);
  });
});

describe('browser client', () => {
  it('posts takeover, handback and input to the pod route', async () => {
    const seen: Array<{ path: string; method?: string; body?: unknown }> = [];
    const client = createBrowserClient('ws 1', async (path, init) => {
      seen.push({ path, method: init?.method, body: init?.body });
      return new Response(JSON.stringify(session()), { status: 200 });
    });
    await client.takeover('pod-1');
    await client.handBack('pod-1');
    await client.sendInput('pod-1', { kind: 'scroll', x: 1, y: 2, deltaX: 0, deltaY: 40 });
    assert.deepEqual(
      seen.map((s) => s.path),
      [
        '/api/workspaces/ws%201/browser/pod-1/takeover',
        '/api/workspaces/ws%201/browser/pod-1/handback',
        '/api/workspaces/ws%201/browser/pod-1/input',
      ]
    );
    assert.ok(seen.every((s) => s.method === 'POST'));
  });

  it('surfaces the server error message', async () => {
    const client = createBrowserClient('w', async () =>
      new Response(JSON.stringify({ error: 'not awaiting operator' }), { status: 409 })
    );
    await assert.rejects(client.takeover('p'), /not awaiting operator/);
  });
});
