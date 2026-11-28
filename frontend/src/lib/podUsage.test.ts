import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { compactCount, formatPodUsage } from './podUsage';

// Run with: node --import jiti/register --test src/lib/podUsage.test.ts

describe('formatPodUsage', () => {
  it('renders cost, turns, tokens and runs', () => {
    assert.equal(
      formatPodUsage({ runs: 3, turns: 40, costUsd: 1.75, outputTokens: 25000, cacheReadTokens: 1050000, cacheWriteTokens: 80000 }),
      '$1.75 · 40 turns · 1.2M tok · 3 runs',
    );
  });
  it('omits the run count for a single run', () => {
    assert.equal(formatPodUsage({ runs: 1, turns: 5, costUsd: 0.1234, inputTokens: 900 }), '$0.12 · 5 turns · 900 tok');
  });
  it('is empty when nothing was reported', () => {
    assert.equal(formatPodUsage(undefined), '');
    assert.equal(formatPodUsage({}), '');
  });
  it('compacts counts', () => {
    assert.equal(compactCount(950), '950');
    assert.equal(compactCount(12345), '12.3k');
    assert.equal(compactCount(4100000), '4.1M');
  });
});
