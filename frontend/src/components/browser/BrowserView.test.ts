import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import type { BrowserSession } from '../../types/browser';
import { BrowserView } from './BrowserView';

// Run with: node --import jiti/register --test src/components/browser/BrowserView.test.ts

const base: BrowserSession = {
  podId: 'p1',
  state: 'agent_active',
  url: 'https://app.example.com/login',
  viewportWidth: 1280,
  viewportHeight: 800,
};

const render = (s: Partial<BrowserSession>, frame = true) =>
  renderToStaticMarkup(
    React.createElement(BrowserView, {
      session: { ...base, ...s },
      frame: frame ? { podId: 'p1', data: 'AAAA' } : undefined,
      onTakeover: () => undefined,
      onHandBack: () => undefined,
      onInput: () => undefined,
    })
  );

describe('BrowserView states', () => {
  it('shows the frame, URL and agent control with a Take over button', () => {
    const html = render({});
    assert.match(html, /data:image\/jpeg;base64,AAAA/);
    assert.match(html, /https:\/\/app\.example\.com\/login/);
    assert.match(html, /Agent in control/);
    assert.match(html, /Take over/);
    assert.doesNotMatch(html, /Hand back/);
  });

  it('shows the agent reason and auth-wall alert while awaiting the operator', () => {
    const html = render({ state: 'awaiting_operator', reason: 'Google 2FA prompt' });
    assert.match(html, /role="alert"/);
    assert.match(html, /Google 2FA prompt/);
    assert.match(html, /Agent needs you/);
    assert.match(html, /Take over/);
  });

  it('shows operator control with Hand back instead of Take over', () => {
    const html = render({ state: 'operator_active' });
    assert.match(html, /You are in control/);
    assert.match(html, /Hand back/);
    assert.doesNotMatch(html, /Take over/);
    assert.match(html, /data-controller="operator"/);
  });

  it('shows placeholders without frames and no controls when closed or errored', () => {
    assert.match(render({ state: 'starting' }, false), /Waiting for first frame/);
    const closed = render({ state: 'closed' }, false);
    assert.match(closed, /Browser session closed/);
    assert.doesNotMatch(closed, /Take over|Hand back/);
    assert.match(render({ state: 'error', error: 'chromium crashed' }, false), /chromium crashed/);
  });

  it('falls back to about:blank when there is no URL yet', () => {
    assert.match(render({ url: '' }), /about:blank/);
  });

  it('sizes the surface from the frame, falling back to the session size', () => {
    const html = (width?: number, height?: number) =>
      renderToStaticMarkup(
        React.createElement(BrowserView, {
          session: base,
          frame: { podId: 'p1', data: 'AAAA', width, height },
          onTakeover: () => undefined,
          onHandBack: () => undefined,
          onInput: () => undefined,
        })
      );
    assert.match(html(480, 600), /aspect-ratio:480 \/ 600/);
    assert.match(html(), /aspect-ratio:1280 \/ 800/);
  });
});
