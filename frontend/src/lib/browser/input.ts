import type { BrowserInput, MouseButton } from '../../types/browser';

export interface Size {
  width: number;
  height: number;
}

// Map a pointer position inside the displayed frame to remote viewport pixels.
export function toViewportPoint(
  clientX: number,
  clientY: number,
  rect: { left: number; top: number; width: number; height: number },
  viewport: Size
): { x: number; y: number } {
  if (rect.width <= 0 || rect.height <= 0) return { x: 0, y: 0 };
  const clamp = (v: number, max: number) => Math.min(max, Math.max(0, v));
  return {
    x: Math.round(clamp((clientX - rect.left) / rect.width, 1) * viewport.width),
    y: Math.round(clamp((clientY - rect.top) / rect.height, 1) * viewport.height),
  };
}

const BUTTONS: MouseButton[] = ['left', 'middle', 'right'];
export const buttonName = (b: number): MouseButton => BUTTONS[b] ?? 'left';

export function keyInput(
  action: 'down' | 'up',
  e: Pick<KeyboardEvent, 'key' | 'code' | 'shiftKey' | 'ctrlKey' | 'altKey' | 'metaKey'>
): BrowserInput {
  return {
    kind: 'key',
    action,
    key: e.key,
    code: e.code,
    text: action === 'down' && e.key.length === 1 ? e.key : undefined,
    shift: e.shiftKey,
    ctrl: e.ctrlKey,
    alt: e.altKey,
    meta: e.metaKey,
  };
}
