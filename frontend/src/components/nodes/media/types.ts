import type { MediaNode } from '../../../types/board';

export type LoadState = 'loading' | 'loaded' | 'error';

/** What a body reports when it fails. Without it, the chrome asks the hub why with a HEAD request. */
export interface FailureInfo {
  status: number;
  message?: string;
}

/** Props every per-kind body receives. A body calls `onLoad` or `onError` once per mount. */
export interface MediaBodyProps {
  node: MediaNode;
  url: string;
  caption: string;
  onLoad: () => void;
  onError: (info?: FailureInfo) => void;
}
