import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  Download,
  ExternalLink,
  File as FileIcon,
  FileText,
  Film,
  Image as ImageIcon,
  Maximize2,
  Music,
  RotateCcw,
} from 'lucide-react';
import type { MediaKind, MediaNode } from '../../types/board';
import { IMAGE_FOOTER_HEIGHT, imageCaption, imageRawUrl } from '../../lib/imageNode';
import {
  describeMediaFailure,
  mediaCanExpand,
  mediaCanOpenInTab,
  undecodableMessage,
} from '../../lib/mediaNode';
import { AudioBody } from './media/AudioBody';
import { FileBody } from './media/FileBody';
import { ImageBody } from './media/ImageBody';
import { MediaLightbox } from './media/MediaLightbox';
import { PdfBody } from './media/PdfBody';
import { TextBody } from './media/TextBody';
import { VideoBody } from './media/VideoBody';
import type { FailureInfo, LoadState, MediaBodyProps } from './media/types';

interface MediaNodeViewProps {
  node: MediaNode;
  deviceName?: string;
  selected: boolean;
  onUpdate: (patch: Partial<MediaNode>) => void;
  onResizeStart: (e: React.PointerEvent) => void;
}

const FOOTER_BUTTON =
  'inline-flex items-center justify-center w-6 h-6 rounded-md text-[#5B6270] dark:text-[#94A0B8] hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 transition-colors cursor-pointer';

const ICONS: Record<MediaKind, React.ComponentType<{ className?: string }>> = {
  image: ImageIcon,
  svg: ImageIcon,
  video: Film,
  audio: Music,
  pdf: FileText,
  text: FileText,
  file: FileIcon,
};

/** Image and SVG bodies never take pointer events; every other body does once the node is selected. */
const PASSIVE_KINDS = new Set<MediaKind>(['image', 'svg']);

export const MediaNodeView: React.FC<MediaNodeViewProps> = ({
  node,
  deviceName,
  selected,
  onUpdate,
  onResizeStart,
}) => {
  const { mediaKind: kind } = node;
  const url = imageRawUrl(node.deviceId, node.filePath);
  const downloadUrl = imageRawUrl(node.deviceId, node.filePath, true);
  const caption = imageCaption(node);
  const [state, setState] = useState<LoadState>('loading');
  const [failure, setFailure] = useState('');
  // Set when the body couldn't say why it failed, so the chrome asks the hub.
  const [needsProbe, setNeedsProbe] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [fullOpen, setFullOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(node.title ?? '');
  const inputRef = useRef<HTMLInputElement>(null);
  const rootRef = useRef<HTMLDivElement>(null);

  // Reset when the node points at a different file or the hub confirms its kind.
  useEffect(() => {
    setState('loading');
    setFailure('');
    setNeedsProbe(false);
  }, [url, kind]);

  useEffect(() => {
    if (editing) {
      inputRef.current?.focus();
      inputRef.current?.select();
    } else {
      setDraft(node.title ?? '');
    }
  }, [editing, node.title]);

  const handleLoad = useCallback(() => setState('loaded'), []);
  const handleError = useCallback(
    (info?: FailureInfo) => {
      setState('error');
      if (info) {
        setNeedsProbe(false);
        setFailure(describeMediaFailure(info.status, kind, info.message));
      } else {
        setFailure('');
        setNeedsProbe(true);
      }
    },
    [kind]
  );

  // An <img>, <video> or <audio> can't expose the HTTP status, so HEAD once to explain the failure.
  useEffect(() => {
    if (state !== 'error' || !needsProbe) return;
    const ctrl = new AbortController();
    fetch(url, { method: 'HEAD', credentials: 'include', signal: ctrl.signal })
      .then((res) => {
        if (ctrl.signal.aborted) return;
        setFailure(res.ok ? undecodableMessage(kind) : describeMediaFailure(res.status, kind));
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setFailure('Could not reach the hub');
      });
    return () => ctrl.abort();
  }, [state, needsProbe, url, kind, attempt]);

  const openFull = () => {
    // Never let the inline player keep going behind the expanded one.
    rootRef.current?.querySelectorAll('video, audio').forEach((m) => (m as HTMLMediaElement).pause());
    setFullOpen(true);
  };

  const commitCaption = () => {
    setEditing(false);
    const next = draft.trim();
    if (next !== (node.title ?? '')) onUpdate({ title: next });
  };

  const expandable = mediaCanExpand(kind);
  const Icon = ICONS[kind ?? 'file'];
  // Players, PDF and text need the pointer, but only once selected, so an unselected node still drags.
  const interactive = kind !== undefined && !PASSIVE_KINDS.has(kind);
  const bodyProps: MediaBodyProps = { node, url, caption, onLoad: handleLoad, onError: handleError };

  return (
    <div
      ref={rootRef}
      data-media-kind={kind ?? 'pending'}
      // Double-click expands images only; players and text keep native double-click behavior.
      onDoubleClick={() => !interactive && expandable && state === 'loaded' && openFull()}
      className={`relative h-full w-full rounded-xl bg-white dark:bg-[#171B24] border flex flex-col overflow-hidden shadow-[0_2px_10px_rgba(15,18,24,0.05)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.3)] transition-colors duration-150 ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
          : 'border-[#E5E2D9] dark:border-[#283040]'
      }`}
    >
      <div className="relative flex-1 min-h-0 bg-[#FAF9F7] dark:bg-[#0F1218]">
        {state === 'loading' && (
          <div
            aria-hidden="true"
            data-media-skeleton
            className="absolute inset-0 motion-safe:animate-pulse bg-[#F2F0EB] dark:bg-[#1B2130] flex items-center justify-center"
          >
            <Icon className="w-6 h-6 text-[#B8B3A6] dark:text-[#3A4458]" />
          </div>
        )}
        {state === 'error' ? (
          <div
            role="alert"
            onPointerDown={(e) => e.stopPropagation()}
            className="absolute inset-0 flex flex-col items-center justify-center gap-1.5 px-4 text-center"
          >
            <AlertTriangle className="w-5 h-5 text-[#DC2626] dark:text-[#F87171]" />
            <p className="text-[11px] leading-snug text-[#5B6270] dark:text-[#94A0B8] break-words">
              {failure || 'Could not load file'}
            </p>
            <div className="flex items-center gap-3">
              <button
                type="button"
                onClick={() => {
                  setState('loading');
                  setFailure('');
                  setAttempt((n) => n + 1);
                }}
                className="inline-flex items-center gap-1 text-[11px] font-medium text-[#E05A47] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 rounded cursor-pointer"
              >
                <RotateCcw className="w-3 h-3" />
                Retry
              </button>
              <a
                href={downloadUrl}
                download
                className="inline-flex items-center gap-1 text-[11px] font-medium text-[#5B6270] dark:text-[#94A0B8] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 rounded"
              >
                <Download className="w-3 h-3" />
                Download
              </a>
            </div>
          </div>
        ) : (
          kind && (
            <div
              data-media-body={kind}
              style={{ pointerEvents: interactive && selected ? 'auto' : 'none' }}
              onPointerDown={interactive && selected ? (e) => e.stopPropagation() : undefined}
              className="absolute inset-0"
              key={`${url}#${kind}#${attempt}`}
            >
              <MediaBody {...bodyProps} loaded={state === 'loaded'} />
            </div>
          )
        )}
      </div>

      <div
        style={{ height: IMAGE_FOOTER_HEIGHT }}
        onPointerDown={(e) => {
          // Buttons and the caption input keep their own clicks; the rest of the footer drags the node.
          if ((e.target as HTMLElement).closest('button, a, input')) e.stopPropagation();
        }}
        className="shrink-0 box-border px-2.5 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8] pr-8"
      >
        <div className="min-w-0 flex flex-col leading-tight">
          {editing ? (
            <input
              ref={inputRef}
              value={draft}
              maxLength={200}
              aria-label="Caption"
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
          {expandable && (
            <button
              type="button"
              onClick={openFull}
              disabled={state !== 'loaded'}
              aria-label="Expand"
              title="Expand"
              className={`${FOOTER_BUTTON} disabled:opacity-35 disabled:pointer-events-none`}
            >
              <Maximize2 className="w-3 h-3" />
            </button>
          )}
          {mediaCanOpenInTab(kind) && (
            <a
              href={url}
              target="_blank"
              rel="noreferrer"
              aria-label="Open in new tab"
              title="Open in new tab"
              className={FOOTER_BUTTON}
            >
              <ExternalLink className="w-3 h-3" />
            </a>
          )}
          <a
            href={downloadUrl}
            download
            aria-label="Download"
            title="Download"
            className={FOOTER_BUTTON}
          >
            <Download className="w-3 h-3" />
          </a>
        </div>
      </div>

      <div
        onPointerDown={(e) => {
          e.stopPropagation();
          onResizeStart(e);
        }}
        title="Drag to resize"
        className="absolute bottom-1.5 right-1.5 w-5 h-5 cursor-nwse-resize flex items-end justify-end p-1 opacity-40 hover:opacity-100 transition-opacity"
      >
        <svg width="10" height="10" viewBox="0 0 10 10" className="text-[#5B6270] dark:text-[#94A0B8]">
          <path d="M9 1L1 9M9 5L5 9" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
        </svg>
      </div>

      {fullOpen && kind && (
        <MediaLightbox
          caption={caption}
          url={url}
          downloadUrl={downloadUrl}
          onClose={() => setFullOpen(false)}
        >
          <ExpandedBody node={node} url={url} caption={caption} />
        </MediaLightbox>
      )}
    </div>
  );
};

/** Picks the body for the node's kind. */
export const MediaBody: React.FC<MediaBodyProps & { loaded?: boolean }> = ({ loaded = false, ...props }) => {
  switch (props.node.mediaKind) {
    case 'image':
    case 'svg':
      return <ImageBody {...props} loaded={loaded} />;
    case 'video':
      return <VideoBody {...props} />;
    case 'audio':
      return <AudioBody {...props} />;
    case 'pdf':
      return <PdfBody {...props} />;
    case 'text':
      return <TextBody {...props} />;
    case 'file':
      return <FileBody {...props} />;
    default:
      return null;
  }
};

const noop = () => {};

/** Large view inside the lightbox. It loads its own copy, so it needs no load/error wiring. */
const ExpandedBody: React.FC<{ node: MediaNode; url: string; caption: string }> = ({
  node,
  url,
  caption,
}) => {
  switch (node.mediaKind) {
    case 'image':
    case 'svg':
      return (
        <img
          src={url}
          alt={caption}
          draggable={false}
          className="max-w-full max-h-full object-contain rounded-lg shadow-2xl bg-[#0F1218]"
        />
      );
    case 'video':
      return (
        <video
          src={url}
          aria-label={caption}
          controls
          preload="metadata"
          playsInline
          className="max-w-full max-h-full rounded-lg shadow-2xl bg-black"
        />
      );
    case 'pdf':
      return (
        <div className="w-[min(90vw,64rem)] h-full rounded-lg overflow-hidden bg-white">
          <PdfBody node={node} url={url} caption={caption} onLoad={noop} onError={noop} />
        </div>
      );
    case 'text':
      return (
        <div className="w-[min(90vw,64rem)] h-full rounded-lg overflow-hidden bg-white dark:bg-[#171B24] shadow-2xl">
          <TextBody node={node} url={url} caption={caption} compact={false} onLoad={noop} onError={noop} />
        </div>
      );
    default:
      return null;
  }
};
