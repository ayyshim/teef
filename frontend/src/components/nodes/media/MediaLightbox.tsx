import React, { useEffect, useRef } from 'react';
import { createPortal } from 'react-dom';
import { Download, ExternalLink, X } from 'lucide-react';

interface MediaLightboxProps {
  caption: string;
  url: string;
  downloadUrl: string;
  onClose: () => void;
  children: React.ReactNode;
}

/** Keys the native player controls need; everything else is kept from the canvas shortcuts. */
const PLAYER_TAGS = new Set(['VIDEO', 'AUDIO']);

const LINK =
  'inline-flex items-center gap-1 text-white hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70 rounded';

/** Expanded view for any kind that has one. The content is passed in by the caller. */
export const MediaLightbox: React.FC<MediaLightboxProps> = ({
  caption,
  url,
  downloadUrl,
  onClose,
  children,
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
      const tag = (e.target as HTMLElement | null)?.tagName ?? '';
      if (e.key !== 'Tab' && !PLAYER_TAGS.has(tag)) e.stopPropagation();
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
        aria-label="Close expanded view"
        className="absolute top-4 right-4 w-9 h-9 rounded-full bg-white/10 hover:bg-white/20 text-white inline-flex items-center justify-center focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70 cursor-pointer"
      >
        <X className="w-4 h-4" />
      </button>
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex items-center justify-center max-w-full max-h-[calc(100vh-7rem)] w-full min-h-0 flex-1"
      >
        {children}
      </div>
      <div onClick={(e) => e.stopPropagation()} className="flex items-center gap-3 text-xs text-white/85">
        <span className="font-medium truncate max-w-[50vw]">{caption}</span>
        <a href={url} target="_blank" rel="noreferrer" className={LINK}>
          Open in new tab <ExternalLink className="w-3 h-3" />
        </a>
        <a href={downloadUrl} download className={LINK}>
          Download <Download className="w-3 h-3" />
        </a>
      </div>
    </div>,
    document.body
  );
};
