import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { describe, it } from 'node:test';

// Run with: JITI_JSX=1 node --import jiti/register --test src/App.keys.test.ts
//
// Regression: CanvasViewport, WorkspaceDrawer and the modals were siblings that all used
// key={activeBoard.id}. Duplicate sibling keys break React reconciliation, so switching
// workspaces left the previous canvas mounted next to the new one (ghost canvas).

describe('App workspace-scoped keys', () => {
  it('gives every workspace-keyed element a unique key expression', () => {
    const src = readFileSync(new URL('./App.tsx', import.meta.url), 'utf8');
    const keys = [...src.matchAll(/key=\{([^}]*activeBoard\.id[^}]*)\}/g)].map((m) => m[1].trim());
    assert.ok(keys.length >= 2, 'expected workspace-keyed elements in App.tsx');
    const dupes = keys.filter((k, i) => keys.indexOf(k) !== i);
    assert.deepEqual(dupes, [], `duplicate keys: ${dupes.join(', ')}`);
  });
});
