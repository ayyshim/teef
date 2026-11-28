import { useEffect, useState } from 'react';
import type { FailureInfo } from './types';

/**
 * HEADs the raw URL once. Reports success or the failing status through the callbacks and
 * returns the file size from Content-Length, when the hub sends it.
 */
export function useHeadProbe(
  url: string,
  onLoad: () => void,
  onError: (info?: FailureInfo) => void
): number | undefined {
  const [size, setSize] = useState<number>();

  useEffect(() => {
    const ctrl = new AbortController();
    setSize(undefined);
    fetch(url, { method: 'HEAD', credentials: 'include', signal: ctrl.signal })
      .then((res) => {
        if (ctrl.signal.aborted) return;
        if (!res.ok) return onError({ status: res.status });
        const len = Number(res.headers.get('Content-Length'));
        if (res.headers.has('Content-Length') && Number.isFinite(len)) setSize(len);
        onLoad();
      })
      .catch(() => {
        if (!ctrl.signal.aborted) onError({ status: 0, message: 'Could not reach the hub' });
      });
    return () => ctrl.abort();
  }, [url, onLoad, onError]);

  return size;
}
