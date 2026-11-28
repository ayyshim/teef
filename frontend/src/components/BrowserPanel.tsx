import React, { useEffect, useRef, useState } from 'react';
import { Globe, Hand, Lock, MonitorPlay, ShieldAlert, Undo2, XCircle } from 'lucide-react';
import { AgentNode, BrowserHandoff } from '../types/board';
import { BrowserInput, handoffLabel, openBrowserStream, toPagePoint } from '../lib/browser';

interface BrowserPanelProps {
  agent: AgentNode;
  workspaceId: string;
  onTakeover: () => void;
  onHandBack: (note?: string) => void;
  onDecline: (note?: string) => void;
}

const focusRing =
  'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47] focus-visible:ring-offset-1 dark:focus-visible:ring-offset-[#141821]';

export const HandoffBanner: React.FC<{
  handoff: BrowserHandoff;
  onTakeover: () => void;
  onHandBack: (note?: string) => void;
  onDecline: (note?: string) => void;
}> = ({ handoff, onTakeover, onHandBack, onDecline }) => {
  const [note, setNote] = useState('');
  const active = handoff.status === 'human_active';
  const noteOrUndef = note.trim() || undefined;

  return (
    <div
      role="alert"
      className="p-3.5 rounded-xl bg-[#FFFBEB] dark:bg-[#261E11] border border-[#D97706]/40 space-y-3"
    >
      <div className="flex items-start gap-2.5 text-xs text-[#B45309] dark:text-[#FCD34D]">
        <ShieldAlert className="w-4 h-4 shrink-0 mt-0.5" />
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-semibold">
              {active ? 'You are in control' : 'Agent is asking for a human'}
            </span>
            <span className="px-1.5 py-0.5 rounded bg-[#D97706]/15 text-[10px] font-semibold uppercase tracking-wide">
              {handoffLabel(handoff.kind)}
            </span>
          </div>
          <p className="break-words text-[#92400E] dark:text-[#FDE68A]">
            {handoff.reason || 'The agent did not give a reason.'}
          </p>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <input
          value={note}
          onChange={(e) => setNote(e.target.value)}
          aria-label="Optional note for the agent"
          placeholder={active ? 'Note for the agent (optional)…' : 'Reason if declining (optional)…'}
          className={`flex-1 min-w-[160px] text-xs px-2.5 py-1.5 rounded-lg bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] text-[#14171F] dark:text-[#F1F4F9] ${focusRing}`}
        />
        {active ? (
          <button
            type="button"
            onClick={() => onHandBack(noteOrUndef)}
            className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#16A34A] hover:bg-[#15803D] text-white text-xs font-medium cursor-pointer ${focusRing}`}
          >
            <Undo2 className="w-3.5 h-3.5" />
            Hand back
          </button>
        ) : (
          <>
            <button
              type="button"
              onClick={onTakeover}
              className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#D97706] hover:bg-[#B45309] text-white text-xs font-medium cursor-pointer ${focusRing}`}
            >
              <Hand className="w-3.5 h-3.5" />
              Take over
            </button>
            <button
              type="button"
              onClick={() => onDecline(noteOrUndef)}
              className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[#E5E2D9] dark:border-[#2C3547] text-xs font-medium text-[#5B6270] dark:text-[#CBD5E1] hover:border-[#DC2626] hover:text-[#DC2626] cursor-pointer ${focusRing}`}
            >
              <XCircle className="w-3.5 h-3.5" />
              Decline
            </button>
          </>
        )}
      </div>
    </div>
  );
};

export const BrowserPanel: React.FC<BrowserPanelProps> = ({
  agent,
  workspaceId,
  onTakeover,
  onHandBack,
  onDecline,
}) => {
  const session = agent.browser;
  const sessionId = session?.sessionId;
  const handoff = session?.handoff;
  const open = handoff && (handoff.status === 'pending' || handoff.status === 'human_active');
  const humanDriving = session?.controller === 'human' && handoff?.status === 'human_active';

  const imgRef = useRef<HTMLImageElement>(null);
  const logRef = useRef<HTMLUListElement>(null);
  const streamRef = useRef<ReturnType<typeof openBrowserStream> | null>(null);
  const lastMoveRef = useRef(0);
  const [hasFrame, setHasFrame] = useState(false);
  const [connected, setConnected] = useState(false);

  // Frames go straight to the <img> so a 10fps stream never re-renders React.
  useEffect(() => {
    if (!sessionId) return;
    setHasFrame(false);
    const stream = openBrowserStream(workspaceId, agent.id, {
      onFrame: (data) => {
        if (imgRef.current) imgRef.current.src = `data:image/jpeg;base64,${data}`;
        setHasFrame(true);
      },
      onOpen: () => setConnected(true),
      onClose: () => setConnected(false),
    });
    streamRef.current = stream;
    return () => {
      stream.close();
      streamRef.current = null;
      setConnected(false);
    };
  }, [workspaceId, agent.id, sessionId]);

  const logLength = session?.log.length ?? 0;
  useEffect(() => {
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [logLength]);

  const send = (input: BrowserInput) => streamRef.current?.send(input);
  const point = (clientX: number, clientY: number) => {
    const img = imgRef.current;
    if (!img) return null;
    const page = session?.viewport ?? { width: img.naturalWidth, height: img.naturalHeight };
    if (!page.width || !page.height) return null;
    return toPagePoint(clientX, clientY, img.getBoundingClientRect(), page);
  };

  // Wheel needs a non-passive listener to stop the modal scrolling under the page.
  useEffect(() => {
    const img = imgRef.current;
    if (!img || !humanDriving) return;
    const onWheel = (e: WheelEvent) => {
      const p = point(e.clientX, e.clientY);
      if (!p) return;
      e.preventDefault();
      streamRef.current?.send({ type: 'wheel', ...p, dx: e.deltaX, dy: e.deltaY });
    };
    img.addEventListener('wheel', onWheel, { passive: false });
    return () => img.removeEventListener('wheel', onWheel);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [humanDriving, session?.viewport]);

  const onMouse = (action: 'move' | 'down' | 'up') => (e: React.MouseEvent) => {
    if (!humanDriving) return;
    if (action === 'move') {
      const now = performance.now();
      if (now - lastMoveRef.current < 33) return;
      lastMoveRef.current = now;
    } else {
      (e.currentTarget as HTMLElement).focus();
    }
    const p = point(e.clientX, e.clientY);
    if (p) send({ type: 'mouse', action, ...p, button: e.button });
  };

  const onKey = (action: 'down' | 'up') => (e: React.KeyboardEvent) => {
    if (!humanDriving) return;
    // Shift+Escape releases keyboard capture so keyboard users are never trapped.
    if (e.shiftKey && e.key === 'Escape') {
      (e.currentTarget as HTMLElement).blur();
      return;
    }
    e.preventDefault();
    send({
      type: 'key',
      action,
      key: e.key,
      code: e.code,
      shift: e.shiftKey,
      ctrl: e.ctrlKey,
      alt: e.altKey,
      meta: e.metaKey,
    });
  };

  if (!session) return null;

  return (
    <section aria-label="Browser" className="space-y-3">
      <div className="flex items-center justify-between gap-2 text-xs text-[#5B6270] dark:text-[#94A0B8]">
        <span className="inline-flex items-center gap-1.5 font-medium">
          <MonitorPlay className="w-3.5 h-3.5" />
          Browser
        </span>
        <span
          className={`px-2 py-0.5 rounded-full text-[10px] font-semibold ${
            humanDriving
              ? 'bg-[#D97706]/15 text-[#B45309] dark:text-[#FCD34D]'
              : 'bg-[#2563EB]/10 text-[#2563EB] dark:text-[#60A5FA]'
          }`}
        >
          {humanDriving ? 'You are driving' : 'Agent driving'}
        </span>
      </div>

      {open && handoff && (
        <HandoffBanner
          key={handoff.id}
          handoff={handoff}
          onTakeover={onTakeover}
          onHandBack={onHandBack}
          onDecline={onDecline}
        />
      )}

      <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-[#F2F0EB] dark:bg-[#0F1218] border border-[#E5E2D9] dark:border-[#283040] text-xs font-mono text-[#14171F] dark:text-[#E2E8F0]">
        {session.url.startsWith('https://') ? (
          <Lock className="w-3 h-3 shrink-0 text-[#16A34A]" />
        ) : (
          <Globe className="w-3 h-3 shrink-0" />
        )}
        <span className="truncate" title={session.url}>
          {session.url || 'about:blank'}
        </span>
        {session.title && (
          <span className="ml-auto truncate max-w-[40%] font-sans text-[#5B6270] dark:text-[#94A0B8]">
            {session.title}
          </span>
        )}
      </div>

      <div className="relative rounded-xl overflow-hidden bg-[#0F1218] border border-[#242B3A] aspect-video">
        {!hasFrame && (
          <div className="absolute inset-0 flex items-center justify-center text-xs text-[#94A0B8]">
            {connected ? 'Waiting for first frame…' : 'Connecting to live view…'}
          </div>
        )}
        <img
          ref={imgRef}
          alt={`Live view of ${agent.persona}'s browser`}
          draggable={false}
          tabIndex={humanDriving ? 0 : -1}
          onMouseMove={onMouse('move')}
          onMouseDown={onMouse('down')}
          onMouseUp={onMouse('up')}
          onKeyDown={onKey('down')}
          onKeyUp={onKey('up')}
          onContextMenu={(e) => humanDriving && e.preventDefault()}
          className={`w-full h-full object-contain select-none ${hasFrame ? '' : 'invisible'} ${
            humanDriving
              ? 'cursor-crosshair outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[#D97706]'
              : ''
          }`}
        />
      </div>
      {humanDriving && (
        <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">
          Click the page, then type — keys and mouse go to the browser. Press Shift+Esc to release the keyboard.
        </p>
      )}

      <div className="space-y-1.5">
        <div className="text-xs font-medium text-[#5B6270] dark:text-[#94A0B8]">Browser activity</div>
        <ul
          ref={logRef}
          aria-live="polite"
          className="rounded-xl bg-[#FAF9F6] dark:bg-[#10141C] border border-[#E5E2D9] dark:border-[#283040] p-3 max-h-36 overflow-y-auto space-y-1 text-[11px]"
        >
          {session.log.length === 0 ? (
            <li className="text-[#5B6270] dark:text-[#94A0B8]">No browser activity yet.</li>
          ) : (
            session.log.slice(-100).map((entry) => (
              <li key={entry.id} className="flex items-start gap-2 leading-snug">
                <span className="font-mono-tabular text-[#8D93A0] shrink-0">{entry.time}</span>
                <span
                  className={`shrink-0 font-semibold ${
                    entry.actor === 'human'
                      ? 'text-[#D97706] dark:text-[#FBBF24]'
                      : entry.actor === 'agent'
                        ? 'text-[#2563EB] dark:text-[#60A5FA]'
                        : 'text-[#5B6270] dark:text-[#94A0B8]'
                  }`}
                >
                  {entry.actor}
                </span>
                <span className="break-words text-[#14171F] dark:text-[#E2E8F0]">{entry.text}</span>
              </li>
            ))
          )}
        </ul>
      </div>
    </section>
  );
};
