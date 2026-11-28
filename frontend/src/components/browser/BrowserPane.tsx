import React, { useMemo, useState } from 'react';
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
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Browser live view"
          className="fixed inset-0 z-[60] bg-black/60 flex items-center justify-center p-6"
          onKeyDown={(e) => e.key === 'Escape' && setExpanded(false)}
        >
          <div className="relative w-full max-w-5xl rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] p-4 shadow-xl">
            <button
              type="button"
              onClick={() => setExpanded(false)}
              aria-label="Close expanded browser view"
              className="absolute top-2 right-2 p-1 text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
            >
              <X className="w-4 h-4" />
            </button>
            <div className="pt-4">{view()}</div>
          </div>
        </div>
      )}
    </>
  );
};
