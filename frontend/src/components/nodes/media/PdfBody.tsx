import React, { useCallback, useState } from 'react';
import { ExternalLink } from 'lucide-react';
import { useHeadProbe } from './useHeadProbe';
import type { MediaBodyProps } from './types';

/**
 * Embeds the PDF once the hub confirms it can serve it. Isolation comes from the response's
 * `CSP: sandbox`, so there is no sandbox attribute here. The fallback covers browsers without a
 * PDF viewer.
 */
export const PdfBody: React.FC<MediaBodyProps> = ({ url, caption, onLoad, onError }) => {
  const [ready, setReady] = useState(false);
  useHeadProbe(
    url,
    useCallback(() => {
      setReady(true);
      onLoad();
    }, [onLoad]),
    onError
  );
  if (!ready) return null;
  return (
    <object data={url} type="application/pdf" aria-label={caption} className="h-full w-full bg-white">
      <div className="h-full flex flex-col items-center justify-center gap-2 px-4 text-center text-xs text-[#5B6270] dark:text-[#94A0B8]">
        <p>This browser can’t show PDFs inline.</p>
        <a
          href={url}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 font-medium text-[#E05A47] hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 rounded"
        >
          Open PDF <ExternalLink className="w-3 h-3" />
        </a>
      </div>
    </object>
  );
};
