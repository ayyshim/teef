import React, { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { AlertTriangle, ExternalLink, Image as ImageIcon, Maximize2, RotateCcw, X } from 'lucide-react';
import { ImageNode } from '../../types/board';
import {
  IMAGE_FOOTER_HEIGHT,
  describeImageFailure,
  imageCaption,
  imageRawUrl,
  setImageRatio,
} from '../../lib/imageNode';

interface ImageNodeViewProps {
  node: ImageNode;
  deviceName?: string;
  selected: boolean;
  onUpdate: (patch: Partial<ImageNode>) => void;
  onResizeStart: (e: React.PointerEvent) => void;
}

type LoadState = 'loading' | 'loaded' | 'error';

const FOOTER_BUTTON =
  'inline-flex items-center justify-center w-6 h-6 rounded-md text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 transition-colors cursor-pointer';

export const ImageNodeView: React.FC<ImageNodeViewProps> = ({
  node,
  deviceName,
  selected,
  onUpdate,
  onResizeStart,
}) => {
  const url = imageRawUrl(node.deviceId, node.filePath);
  const caption = imageCaption(node);
  const [state, setState] = useState<LoadState>('loading');
  const [failure, setFailure] = useState('');
  const [attempt, setAttempt] = useState(0);
  const [fullOpen, setFullOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(node.title ?? '');
  const inputRef = useRef<HTMLInputElement>(null);

  // Reset when the node points at a different file.
  useEffect(() => {
    setState('loading');
    setFailure('');
  }, [url]);

  useEffect(() => {
    if (editing) {
      inputRef.current?.focus();
      inputRef.current?.select();
    } else {
      setDraft(node.title ?? '');
    }
  }, [editing, node.title]);

  // An <img> can't expose the HTTP status, so ask once to explain the failure.
  useEffect(() => {
    if (state !== 'error') return;
    const ctrl = new AbortController();
    setFailure('');
    fetch(url, { credentials: 'include', signal: ctrl.signal })
      .then(async (res) => {
        if (ctrl.signal.aborted) return;
        if (res.ok) {
          setFailure('Image could not be decoded');
          return;
        }
        let message: string | undefined;
        try {
          const body = (await res.json()) as { error?: unknown };
          if (typeof body.error === 'string') message = body.error;
        } catch {
          /* non-JSON error body */
        }
        if (!ctrl.signal.aborted) setFailure(describeImageFailure(res.status, message));
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setFailure('Could not reach the hub');
      });
    return () => ctrl.abort();
  }, [state, url, attempt]);

  const commitCaption = () => {
    setEditing(false);
    const next = draft.trim();
    if (next !== (node.title ?? '')) onUpdate({ title: next });
  };

  return (
    <div
      onDoubleClick={() => state === 'loaded' && setFullOpen(true)}
      className={`relative h-full w-full rounded-xl bg-white dark:bg-[#171B24] border flex flex-col overflow-hidden shadow-[0_2px_10px_rgba(15,18,24,0.05)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.3)] transition-colors duration-150 ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
          : 'border-[#E5E2D9] dark:border-[#283040]'
      }`}
    >
      <div className="relative flex-1 min-h-0 bg-[#FAF9F7] dark:bg-[#0F1218] flex items-center justify-center">
        {state === 'loading' && (
          <div
            aria-hidden="true"
            className="absolute inset-0 motion-safe:animate-pulse bg-[#F2F0EB] dark:bg-[#1B2130] flex items-center justify-center"
          >
            <ImageIcon className="w-6 h-6 text-[#B8B3A6] dark:text-[#3A4458]" />
          </div>
        )}
        {state === 'error' ? (
          <div
            role="alert"
            onPointerDown={(e) => e.stopPropagation()}
            className="flex flex-col items-center gap-1.5 px-4 text-center"
          >
            <AlertTriangle className="w-5 h-5 text-[#DC2626] dark:text-[#F87171]" />
            <p className="text-[11px] leading-snug text-[#5B6270] dark:text-[#94A0B8] break-words">
              {failure || 'Could not load image'}
            </p>
            <button
              type="button"
              onClick={() => {
                setState('loading');
                setAttempt((n) => n + 1);
              }}
              className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 rounded cursor-pointer"
            >
              <RotateCcw className="w-3 h-3" />
              Retry
            </button>
          </div>
        ) : (
          <img
            key={`${url}#${attempt}`}
            src={url}
            alt={caption}
            loading="lazy"
            decoding="async"
            draggable={false}
            onLoad={(e) => {
              setImageRatio(node.id, e.currentTarget.naturalWidth, e.currentTarget.naturalHeight);
              setState('loaded');
            }}
            onError={() => setState('error')}
            style={{ pointerEvents: 'none' }}
            className={`max-h-full max-w-full h-full w-full object-contain transition-opacity duration-150 ${
              state === 'loaded' ? 'opacity-100' : 'opacity-0'
            }`}
          />
        )}
      </div>

      <div
        style={{ height: IMAGE_FOOTER_HEIGHT }}
        onPointerDown={(e) => e.stopPropagation()}
        className="shrink-0 box-border px-2.5 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8] pr-8"
      >
        <div className="min-w-0 flex flex-col leading-tight">
          {editing ? (
            <input
              ref={inputRef}
              value={draft}
              maxLength={200}
              aria-label="Image caption"
              placeholder={caption}
              onChange={(e) => setDraft(e.target.value)}
              onBlur={commitCaption}
              onKeyDown={(e) => {
                e.stopPropagation();
                if (e.key === 'Enter') commitCaption();
                if (e.key === 'Escape') {
                  setDraft(node.title ?? '');
                  setEditing(false);
                }
              }}
              className="w-full bg-transparent text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] outline-none border-b border-[#E05A47]"
            />
          ) : (
            <span
              title={`${caption} — double-click to edit caption`}
              onDoubleClick={(e) => {
                e.stopPropagation();
                setEditing(true);
              }}
              className="text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] truncate"
            >
              {caption}
            </span>
          )}
          <span className="font-mono truncate" title={node.filePath}>
            {deviceName || 'Device'}
          </span>
        </div>
        <div className="flex items-center gap-0.5 shrink-0">
          <button
            type="button"
            onClick={() => setFullOpen(true)}
            disabled={state !== 'loaded'}
            aria-label="View full size"
            title="View full size"
            className={`${FOOTER_BUTTON} disabled:opacity-35 disabled:pointer-events-none`}
          >
            <Maximize2 className="w-3 h-3" />
          </button>
          <a
            href={url}
            target="_blank"
            rel="noreferrer"
            aria-label="Open image in new tab"
            title="Open in new tab"
            className={FOOTER_BUTTON}
          >
            <ExternalLink className="w-3 h-3" />
          </a>
        </div>
      </div>

      <div
        onPointerDown={(e) => {
          e.stopPropagation();
          onResizeStart(e);
        }}
        title="Drag to resize image"
        className="absolute bottom-1.5 right-1.5 w-5 h-5 cursor-nwse-resize flex items-end justify-end p-1 opacity-40 hover:opacity-100 transition-opacity"
      >
        <svg width="10" height="10" viewBox="0 0 10 10" className="text-[#5B6270] dark:text-[#94A0B8]">
          <path d="M9 1L1 9M9 5L5 9" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
        </svg>
      </div>

      {fullOpen && (
        <ImageLightbox url={url} caption={caption} onClose={() => setFullOpen(false)} />
      )}
    </div>
  );
};

const ImageLightbox: React.FC<{ url: string; caption: string; onClose: () => void }> = ({
  url,
  caption,
  onClose,
}) => {
  const closeRef = useRef<HTMLButtonElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null;
    closeRef.current?.focus();
    // Capture phase: keep Delete/Backspace etc. from reaching canvas shortcuts while open.
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onCloseRef.current();
      if (e.key !== 'Tab') {
        e.stopPropagation();
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.removeEventListener('keydown', onKey, true);
      prev?.focus?.();
    };
  }, []);

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label={caption}
      onPointerDown={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
      onClick={onClose}
      className="fixed inset-0 z-[200] bg-black/80 backdrop-blur-sm flex flex-col items-center justify-center p-6 gap-3"
    >
      <button
        ref={closeRef}
        type="button"
        onClick={onClose}
        aria-label="Close full size image"
        className="absolute top-4 right-4 w-9 h-9 rounded-full bg-white/10 hover:bg-white/20 text-white inline-flex items-center justify-center focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70 cursor-pointer"
      >
        <X className="w-4 h-4" />
      </button>
      <img
        src={url}
        alt={caption}
        draggable={false}
        onClick={(e) => e.stopPropagation()}
        className="max-w-full max-h-[calc(100vh-7rem)] object-contain rounded-lg shadow-2xl bg-[#0F1218]"
      />
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex items-center gap-3 text-xs text-white/85"
      >
        <span className="font-medium truncate max-w-[60vw]">{caption}</span>
        <a
          href={url}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 text-white hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70 rounded"
        >
          Open in new tab <ExternalLink className="w-3 h-3" />
        </a>
      </div>
    </div>,
    document.body
  );
};
