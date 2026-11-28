import React, { Suspense, lazy, useEffect, useState } from 'react';
import {
  TEXT_PREVIEW_BYTES,
  buildTextPreview,
  previewsTail,
  textPreviewRange,
  type TextPreview as Preview,
} from '../../../lib/mediaNode';
import type { MediaBodyProps } from './types';

const LazyTextPreview = lazy(() => import('./TextPreview'));

/** Reads at most `limit` bytes, cancelling the stream if the server ignored Range and sent more. */
async function readCapped(res: Response, limit: number): Promise<Uint8Array> {
  if (!res.body) return new Uint8Array(await res.arrayBuffer()).subarray(0, limit);
  const reader = res.body.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  while (total <= limit) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    total += value.length;
  }
  void reader.cancel().catch(() => {});
  const out = new Uint8Array(Math.min(total, limit + 1));
  let at = 0;
  for (const c of chunks) {
    if (at >= out.length) break;
    out.set(c.subarray(0, out.length - at), at);
    at += c.length;
  }
  return out;
}

/** Truncated text/markdown/code preview. Range keeps it to 256 KiB; `.log` files show the end. */
export const TextBody: React.FC<MediaBodyProps & { compact?: boolean }> = ({
  node,
  url,
  compact = true,
  onLoad,
  onError,
}) => {
  const [preview, setPreview] = useState<Preview>();

  useEffect(() => {
    const ctrl = new AbortController();
    setPreview(undefined);
    fetch(url, {
      credentials: 'include',
      headers: { Range: textPreviewRange(node.filePath) },
      signal: ctrl.signal,
    })
      .then(async (res) => {
        if (ctrl.signal.aborted) return;
        // 416 is how a server may answer a Range on an empty file.
        if (res.status === 416) {
          setPreview({ text: '' });
          return onLoad();
        }
        if (!res.ok) {
          let message: string | undefined;
          try {
            const body = (await res.json()) as { error?: unknown };
            if (typeof body.error === 'string') message = body.error;
          } catch {
            /* non-JSON error body */
          }
          return onError({ status: res.status, message });
        }
        const bytes = await readCapped(res, TEXT_PREVIEW_BYTES);
        if (ctrl.signal.aborted) return;
        setPreview(
          buildTextPreview({
            bytes,
            status: res.status,
            contentRange: res.headers.get('Content-Range'),
            contentLength: res.headers.get('Content-Length'),
            tail: previewsTail(node.filePath),
          })
        );
        onLoad();
      })
      .catch(() => {
        if (!ctrl.signal.aborted) onError({ status: 0, message: 'Could not reach the hub' });
      });
    return () => ctrl.abort();
  }, [url, node.filePath, onLoad, onError]);

  if (!preview) return null;
  return (
    <div
      tabIndex={0}
      aria-label={`Preview of ${node.filePath}`}
      className="h-full overflow-auto p-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[#E05A47]/50"
    >
      {preview.notice && (
        <p className="mb-2 text-[11px] text-[#B45309] dark:text-[#FBBF24]">{preview.notice}</p>
      )}
      {preview.text === '' ? (
        <p className="text-xs text-[#8D93A0] dark:text-[#6B778F]">This file is empty.</p>
      ) : (
        <Suspense fallback={<p className="text-xs text-[#8D93A0] dark:text-[#6B778F]">Loading preview…</p>}>
          <LazyTextPreview filePath={node.filePath} text={preview.text} compact={compact} />
        </Suspense>
      )}
    </div>
  );
};
