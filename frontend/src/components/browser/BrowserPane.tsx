import React, { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';
import { createBrowserClient } from '../../lib/browser/client';
import { createBrowserController } from '../../lib/browser/controller';
import { useBrowserSession } from '../../lib/browser/store';
import { BrowserView } from './BrowserView';

interface BrowserPaneProps {
  workspaceId: string;
  podId: string;
}

// Connected live view for the pod that owns the browser session. Renders nothing
// until the pod has a session.
export const BrowserPane: React.FC<BrowserPaneProps> = ({ workspaceId, podId }) => {
  const { session, frame } = useBrowserSession(podId);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [expanded, setExpanded] = useState(false);

  const ctl = useMemo(
    () => createBrowserController(createBrowserClient(workspaceId), podId, setError),
    [workspaceId, podId]
  );

  if (!session) return null;

  const run = async (fn: () => Promise<void>) => {
    setError('');
    setBusy(true);
    try {
      await fn();
    } finally {
      setBusy(false);
    }
  };

  const view = (onExpand?: () => void) => (
    <BrowserView
      session={session}
      frame={frame}
      error={error}
      busy={busy}
      onTakeover={() => void run(ctl.takeover)}
      onHandBack={() => void run(ctl.handBack)}
      onInput={(input) => ctl.send(session, input)}
      onExpand={onExpand}
    />
  );

  return (
    <>
      <div onPointerDown={(e) => e.stopPropagation()}>{expanded ? null : view(() => setExpanded(true))}</div>
      {expanded && (
        <ExpandedDialog onClose={() => setExpanded(false)}>{view()}</ExpandedDialog>
      )}
    </>
  );
};

// Portaled to <body>: the canvas world layer has a CSS transform, which would
// otherwise become the containing block for this fixed overlay.
const ExpandedDialog: React.FC<{ onClose: () => void; children: React.ReactNode }> = ({
  onClose,
  children,
}) => {
  const closeRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    closeRef.current?.focus();
  }, []);

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Browser live view"
      tabIndex={-1}
      className="fixed inset-0 z-[60] bg-black/60 flex items-center justify-center p-6 outline-none"
      // Portal events bubble through the React tree: keep them off the canvas node and global shortcuts.
      onPointerDown={(e) => e.stopPropagation()}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === 'Escape') onClose();
      }}
    >
      <div className="relative w-full max-w-5xl max-h-full overflow-y-auto rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] p-4 shadow-xl">
        <button
          ref={closeRef}
          type="button"
          onClick={onClose}
          aria-label="Close expanded browser view"
          className="absolute top-2 right-2 p-1 text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#2563EB]/60 rounded"
        >
          <X className="w-4 h-4" />
        </button>
        <div className="pt-4">{children}</div>
      </div>
    </div>,
    document.body
  );
};
