import React, { Suspense, lazy } from 'react';

// Renderers pull in marked, DOMPurify and highlight.js (~85 kB gzipped), so they load on first use.
const LazyOutputPreview = lazy(() =>
  import('./OutputView').then((m) => ({ default: m.OutputPreview }))
);

export const OutputPreview: React.FC<React.ComponentProps<typeof LazyOutputPreview>> = (props) => (
  <Suspense
    fallback={<p className="text-xs text-[#8D93A0] dark:text-[#6B778F]">Loading preview…</p>}
  >
    <LazyOutputPreview {...props} />
  </Suspense>
);
