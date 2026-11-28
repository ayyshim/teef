import type { PodUsage } from '../types/board';

/** Renders a count as 950, 12.3k or 4.1M. */
export function compactCount(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`;
  return String(n);
}

/** One-line pod usage, e.g. "$1.75 · 40 turns · 1.2M tok". Empty when nothing was reported. */
export function formatPodUsage(u?: PodUsage): string {
  if (!u || !u.runs) return '';
  const tokens = (u.inputTokens ?? 0) + (u.outputTokens ?? 0) + (u.cacheReadTokens ?? 0) + (u.cacheWriteTokens ?? 0);
  const parts = [`$${(u.costUsd ?? 0).toFixed(2)}`, `${u.turns ?? 0} turns`, `${compactCount(tokens)} tok`];
  if (u.runs > 1) parts.push(`${u.runs} runs`);
  return parts.join(' · ');
}
