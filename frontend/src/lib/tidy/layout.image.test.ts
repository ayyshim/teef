import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { MediaNode } from '../../types/board';
import { layoutBoard } from './layout.ts';

// Run: node --test src/lib/tidy/layout.image.test.ts

function image(id: string, extra: Partial<MediaNode> = {}): MediaNode {
  return {
    id,
    type: 'media',
    mediaKind: 'image',
    deviceId: 'dev-1',
    filePath: `/shots/${id}.png`,
    x: 0,
    y: 0,
    width: 360,
    height: 280,
    zIndex: 10,
    ...extra,
  };
}

describe('tidy layout with media nodes', () => {
  it('places every image without overlap', () => {
    const nodes = [image('a'), image('b'), image('c'), image('d')];
    const { positions } = layoutBoard(nodes, { width: 1000, height: 800, zoom: 1 });
    const boxes = nodes.map((n) => positions[n.id]);
    for (const b of boxes) {
      assert.ok(b && b.width > 0 && b.height > 0);
    }
    for (let i = 0; i < boxes.length; i++) {
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i];
        const b = boxes[j];
        const overlap =
          a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y;
        assert.equal(overlap, false, `${nodes[i].id} overlaps ${nodes[j].id}`);
      }
    }
  });

  it('falls back to the default size and enforces the minimum', () => {
    const nodes = [image('zero', { width: 0, height: 0 }), image('tiny', { width: 20, height: 20 })];
    const { positions } = layoutBoard(nodes, { width: 1000, height: 800, zoom: 1 });
    assert.deepEqual([positions.zero.width, positions.zero.height], [360, 280]);
    assert.deepEqual([positions.tiny.width, positions.tiny.height], [160, 120]);
  });
});
