import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { MediaNodeView } from './MediaNodeView';
import type { MediaKind, MediaNode } from '../../types/board';

// Run with: JITI_JSX=1 node --import jiti/register --test src/components/nodes/MediaNodeView.test.ts

const node: MediaNode = {
  id: 'media-1',
  type: 'media',
  mediaKind: 'image',
  deviceId: 'dev 1',
  filePath: '/shots/login page.png',
  x: 0,
  y: 0,
  width: 360,
  height: 280,
  zIndex: 10,
};

function render(overrides: Partial<MediaNode> = {}, selected = false): string {
  return renderToStaticMarkup(
    React.createElement(MediaNodeView, {
      node: { ...node, ...overrides },
      deviceName: 'Studio Mac',
      selected,
      onUpdate: () => {},
      onResizeStart: () => {},
    })
  );
}

const RAW = '/api/devices/dev%201/files/raw?path=';

describe('MediaNodeView kind dispatch', () => {
  it('renders a lazy img pointing at the raw file route for images', () => {
    const html = render();
    assert.match(html, /data-media-body="image"/);
    assert.match(html, /<img[^>]*loading="lazy"/);
    assert.match(html, /decoding="async"/);
    assert.match(html, /draggable="false"/);
    assert.match(html, new RegExp(`src="${RAW.replace(/[?]/g, '\\?')}%2Fshots%2Flogin%20page\\.png"`));
  });

  it('renders SVG only as an img source, never inline or in a frame', () => {
    const html = render({ mediaKind: 'svg', filePath: '/a/logo.svg' });
    assert.match(html, /data-media-body="svg"/);
    assert.match(html, /<img[^>]*src="[^"]*logo\.svg"/);
    assert.doesNotMatch(html, /<iframe|<embed|<object/);
  });

  it('renders video with controls, metadata preload and no autoplay', () => {
    const html = render({ mediaKind: 'video', filePath: '/a/clip.webm' });
    assert.match(html, /data-media-body="video"/);
    assert.match(html, /<video[^>]*controls/);
    assert.match(html, /preload="metadata"/);
    assert.match(html, /playsInline|playsinline/i);
    assert.doesNotMatch(html, /autoplay/i);
  });

  it('renders audio with controls and no autoplay', () => {
    const html = render({ mediaKind: 'audio', filePath: '/a/tone.mp3' });
    assert.match(html, /data-media-body="audio"/);
    assert.match(html, /<audio[^>]*controls/);
    assert.doesNotMatch(html, /autoplay/i);
    assert.match(html, />tone\.mp3</);
  });

  it('mounts the PDF body, which embeds only after the hub confirms the file', () => {
    const html = render({ mediaKind: 'pdf', filePath: '/a/report.pdf' });
    assert.match(html, /data-media-body="pdf"/);
    assert.doesNotMatch(html, /<object/);
    assert.doesNotMatch(html, /<iframe/);
  });

  it('mounts the text body for text kinds', () => {
    const html = render({ mediaKind: 'text', filePath: '/a/notes.md' });
    assert.match(html, /data-media-body="text"/);
    assert.match(html, /data-media-skeleton/);
  });

  it('renders a file card with name, type and a download action', () => {
    const html = render({ mediaKind: 'file', filePath: '/a/archive.zip' });
    assert.match(html, /data-media-body="file"/);
    assert.match(html, />archive\.zip</);
    assert.match(html, /ZIP file/);
    assert.match(html, /Download/);
    assert.match(html, /download=1/);
  });

  it('shows a skeleton and no body when the kind is not known yet', () => {
    const html = render({ mediaKind: undefined });
    assert.match(html, /data-media-kind="pending"/);
    assert.match(html, /data-media-skeleton/);
    assert.doesNotMatch(html, /data-media-body/);
    assert.doesNotMatch(html, /<img|<video|<audio/);
  });

  it('shows a loading skeleton before any body reports in', () => {
    const kinds: MediaKind[] = ['image', 'svg', 'video', 'audio', 'pdf', 'text', 'file'];
    for (const mediaKind of kinds) {
      assert.match(render({ mediaKind }), /motion-safe:animate-pulse/, mediaKind);
    }
  });
});

describe('MediaNodeView chrome', () => {
  it('falls back to the base name and shows the device', () => {
    const html = render();
    assert.match(html, />login page\.png</);
    assert.match(html, />Studio Mac</);
  });

  it('uses the caption when set', () => {
    const html = render({ title: 'Login screen' });
    assert.match(html, />Login screen</);
    assert.match(html, /alt="Login screen"/);
  });

  it('offers expand only for kinds with an expanded view', () => {
    for (const mediaKind of ['image', 'svg', 'video', 'pdf', 'text'] as const) {
      assert.match(render({ mediaKind }), /aria-label="Expand"/, mediaKind);
    }
    for (const mediaKind of ['audio', 'file'] as const) {
      assert.doesNotMatch(render({ mediaKind }), /aria-label="Expand"/, mediaKind);
    }
  });

  it('offers open-in-tab for every kind but file, and download for all', () => {
    assert.match(render({ mediaKind: 'video' }), /aria-label="Open in new tab"/);
    assert.doesNotMatch(render({ mediaKind: 'file' }), /aria-label="Open in new tab"/);
    assert.match(render({ mediaKind: 'file' }), /aria-label="Download"/);
    assert.match(render({ mediaKind: 'image' }), /aria-label="Download"/);
  });

  it('keeps pointer events off passive bodies and enables them on interactive ones when selected', () => {
    assert.match(render({ mediaKind: 'image' }, true), /data-media-body="image"[^>]*pointer-events:none/);
    assert.match(render({ mediaKind: 'video' }, false), /data-media-body="video"[^>]*pointer-events:none/);
    assert.match(render({ mediaKind: 'video' }, true), /data-media-body="video"[^>]*pointer-events:auto/);
  });

  it('has an accessible resize handle and marks the selected state', () => {
    assert.match(render(), /title="Drag to resize"/);
    assert.match(render({}, true), /border-\[#E05A47\]/);
  });
});
