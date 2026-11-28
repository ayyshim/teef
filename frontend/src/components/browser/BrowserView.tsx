import React, { useEffect, useRef } from 'react';
import { Globe, Hand, Maximize2, MousePointer2, ShieldAlert, Undo2 } from 'lucide-react';
import type { BrowserFrame, BrowserInput, BrowserSession } from '../../types/browser';
import { buttonName, keyInput, toViewportPoint } from '../../lib/browser/input';
import { describeSession, type BrowserTone } from '../../lib/browser/status';

export interface BrowserViewProps {
  session: BrowserSession;
  frame?: BrowserFrame;
  error?: string;
  busy?: boolean;
  onTakeover: () => void;
  onHandBack: () => void;
  onInput: (input: BrowserInput) => void;
  onExpand?: () => void;
}

const TONE_CLASS: Record<BrowserTone, string> = {
  agent: 'bg-[#EFF6FF] text-[#1D4ED8] border-[#2563EB]/30 dark:bg-[#12203A] dark:text-[#93C5FD]',
  operator: 'bg-[#F0FDF4] text-[#15803D] border-[#16A34A]/40 dark:bg-[#0F2A1B] dark:text-[#86EFAC]',
  attention: 'bg-[#FFFBEB] text-[#B45309] border-[#D97706]/50 dark:bg-[#2A1F0C] dark:text-[#FCD34D]',
  idle: 'bg-[#F4F2EC] text-[#5B6270] border-[#E5E2D9] dark:bg-[#1B2130] dark:text-[#94A0B8] dark:border-[#283040]',
  error: 'bg-[#FEF2F2] text-[#B91C1C] border-[#DC2626]/30 dark:bg-[#2A161A] dark:text-[#FCA5A5]',
};

const FRAME_RING: Record<BrowserTone, string> = {
  agent: 'border-[#2563EB]/40',
  operator: 'border-[#16A34A] ring-2 ring-[#16A34A]/30',
  attention: 'border-[#D97706] ring-2 ring-[#D97706]/30',
  idle: 'border-[#E5E2D9] dark:border-[#283040]',
  error: 'border-[#DC2626]/50',
};

export const BrowserView: React.FC<BrowserViewProps> = ({
  session,
  frame,
  error,
  busy,
  onTakeover,
  onHandBack,
  onInput,
  onExpand,
}) => {
  const status = describeSession(session);
  const surfaceRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef(onInput);
  inputRef.current = onInput;
  const operating = status.controller === 'operator';
  // The frame carries the size of the image on screen; session size can be stale after a viewport change or popup.
  const viewport = {
    width: frame?.width || session.viewportWidth,
    height: frame?.height || session.viewportHeight,
  };

  // Wheel must be non-passive so page scroll stays with the remote browser.
  useEffect(() => {
    const el = surfaceRef.current;
    if (!el || !operating) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      e.stopPropagation();
      const p = toViewportPoint(e.clientX, e.clientY, el.getBoundingClientRect(), viewport);
      inputRef.current({ kind: 'scroll', ...p, deltaX: e.deltaX, deltaY: e.deltaY });
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [operating, viewport.width, viewport.height]);

  const point = (e: React.PointerEvent | React.MouseEvent) =>
    toViewportPoint(e.clientX, e.clientY, e.currentTarget.getBoundingClientRect(), viewport);

  const inputHandlers = operating
    ? {
        onPointerMove: (e: React.PointerEvent) =>
          onInput({ kind: 'mouse', action: 'move', ...point(e) }),
        onPointerDown: (e: React.PointerEvent) => {
          e.stopPropagation();
          e.currentTarget.setPointerCapture?.(e.pointerId);
          (e.currentTarget as HTMLElement).focus();
          onInput({ kind: 'mouse', action: 'down', button: buttonName(e.button), ...point(e) });
        },
        onPointerUp: (e: React.PointerEvent) =>
          onInput({ kind: 'mouse', action: 'up', button: buttonName(e.button), ...point(e) }),
        onContextMenu: (e: React.MouseEvent) => e.preventDefault(),
        onKeyDown: (e: React.KeyboardEvent) => {
          e.preventDefault();
          e.stopPropagation();
          onInput(keyInput('down', e.nativeEvent));
        },
        onKeyUp: (e: React.KeyboardEvent) => {
          e.preventDefault();
          e.stopPropagation();
          onInput(keyInput('up', e.nativeEvent));
        },
      }
    : {};

  const src = frame ? `data:${frame.mime ?? 'image/jpeg'};base64,${frame.data}` : '';

  return (
    <div className="space-y-1.5" data-testid="browser-view" data-controller={status.controller} data-state={session.state}>
      <div className="flex items-center justify-between gap-2">
        <span
          role="status"
          aria-live="polite"
          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full border text-[11px] font-semibold ${TONE_CLASS[status.tone]}`}
        >
          {status.controller === 'operator' ? (
            <MousePointer2 className="w-3 h-3" aria-hidden="true" />
          ) : status.tone === 'attention' ? (
            <ShieldAlert className="w-3 h-3" aria-hidden="true" />
          ) : (
            <Globe className="w-3 h-3" aria-hidden="true" />
          )}
          {status.label}
        </span>
        <div className="flex items-center gap-1.5" onPointerDown={(e) => e.stopPropagation()}>
          {onExpand && (
            <button
              type="button"
              onClick={onExpand}
              aria-label="Expand browser view"
              className="p-1 rounded text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] focus-visible:outline-2 focus-visible:outline-[#E05A47] cursor-pointer"
            >
              <Maximize2 className="w-3.5 h-3.5" />
            </button>
          )}
          {status.canTakeOver && (
            <button
              type="button"
              onClick={onTakeover}
              disabled={busy}
              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-[#E05A47] hover:bg-[#C94A38] disabled:opacity-60 text-white text-xs font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#E05A47] cursor-pointer"
            >
              <Hand className="w-3.5 h-3.5" aria-hidden="true" />
              Take over
            </button>
          )}
          {status.canHandBack && (
            <button
              type="button"
              onClick={onHandBack}
              disabled={busy}
              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-[#16A34A] hover:bg-[#15803D] disabled:opacity-60 text-white text-xs font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#16A34A] cursor-pointer"
            >
              <Undo2 className="w-3.5 h-3.5" aria-hidden="true" />
              Hand back
            </button>
          )}
        </div>
      </div>

      {session.state === 'awaiting_operator' && (
        <div
          role="alert"
          className="px-2.5 py-1.5 rounded-lg bg-[#FFFBEB] dark:bg-[#261E11] border border-[#D97706]/40 text-[11px] text-[#B45309] dark:text-[#FCD34D]"
        >
          <span className="font-semibold">Needs you: </span>
          {session.reason || 'The agent asked you to take over this page.'}
        </div>
      )}

      <div
        className="truncate text-[11px] font-mono text-[#5B6270] dark:text-[#94A0B8]"
        title={session.url}
      >
        {session.url || 'about:blank'}
      </div>

      <div
        ref={surfaceRef}
        tabIndex={operating ? 0 : -1}
        aria-label={operating ? 'Remote browser — your keyboard and mouse control it' : 'Remote browser (view only)'}
        style={{ aspectRatio: `${viewport.width} / ${viewport.height}` }}
        className={`relative w-full overflow-hidden rounded-lg border bg-[#10141C] touch-none focus-visible:outline-2 focus-visible:outline-[#16A34A] ${FRAME_RING[status.tone]} ${operating ? 'cursor-crosshair' : ''}`}
        {...inputHandlers}
      >
        {src ? (
          <img
            src={src}
            alt={session.title ? `Live view: ${session.title}` : 'Live browser view'}
            draggable={false}
            className="absolute inset-0 w-full h-full object-fill select-none pointer-events-none"
          />
        ) : (
          <div className="absolute inset-0 flex items-center justify-center text-[11px] text-[#8692AA] px-3 text-center">
            {session.state === 'error'
              ? session.error || 'Browser session failed'
              : session.state === 'closed'
                ? 'Browser session closed'
                : 'Waiting for first frame…'}
          </div>
        )}
        {!status.live && src && (
          <div className="absolute inset-0 bg-black/40 flex items-center justify-center text-xs text-white">
            {status.label}
          </div>
        )}
      </div>

      {error && (
        <div role="alert" className="text-[11px] text-[#B91C1C] dark:text-[#FCA5A5]">
          {error}
        </div>
      )}
    </div>
  );
};
