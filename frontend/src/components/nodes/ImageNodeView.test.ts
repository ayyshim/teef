import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ImageNodeView } from './ImageNodeView';
import type { ImageNode } from '../../types/board';

// Run with: JITI_JSX=1 node --import jiti/register --test src/components/nodes/ImageNodeView.test.ts

const node: ImageNode = {
  id: 'img-1',
  type: 'image',
  deviceId: 'dev 1',
  filePath: '/shots/login page.png',
  x: 0,
  y: 0,
  width: 360,
  height: 280,
  zIndex: 10,
};

function render(overrides: Partial<ImageNode> = {}, selected = false): string {
  return renderToStaticMarkup(
    React.createElement(ImageNodeView, {
      node: { ...node, ...overrides },
      deviceName: 'Studio Mac',
      selected,
      onUpdate: () => {},
      onResizeStart: () => {},
    })
  );
}

describe('ImageNodeView', () => {
  it('renders a lazy img pointing at the raw file route', () => {
    const html = render();
    assert.match(html, /<img[^>]*loading="lazy"/);
    assert.match(html, /decoding="async"/);
    assert.match(html, /draggable="false"/);
    assert.match(
      html,
      /src="\/api\/devices\/dev%201\/files\/raw\?path=%2Fshots%2Flogin%20page\.png"/
    );
  });

  it('shows a loading skeleton before the image loads', () => {
    assert.match(render(), /motion-safe:animate-pulse/);
  });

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

  it('offers full size and new-tab controls with accessible names', () => {
    const html = render();
    assert.match(html, /aria-label="View full size"/);
    assert.match(html, /aria-label="Open image in new tab"/);
    assert.match(html, /title="Drag to resize image"/);
  });

  it('marks the selected state', () => {
    assert.match(render({}, true), /border-\[#E05A47\]/);
  });
});
