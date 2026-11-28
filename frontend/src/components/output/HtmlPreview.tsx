import React, { useMemo } from 'react';
import { prototypeDoc } from '../../lib/output/formats';
import type { RendererProps } from './types';

export const HtmlPreview: React.FC<RendererProps> = ({ filePath, text, assets }) => {
  const doc = useMemo(() => prototypeDoc(text, assets), [text, assets]);
  return (
    <iframe
      title={`Prototype preview of ${filePath}`}
      // Scripts run in an opaque origin with no access to Teef's DOM, cookies or storage.
      // Never add allow-same-origin: together with allow-scripts it lifts the sandbox.
      sandbox="allow-scripts"
      referrerPolicy="no-referrer"
      srcDoc={doc}
      className="block w-full h-[60vh] min-h-[360px] rounded-lg border border-[#E5E2D9] dark:border-[#283040] bg-white"
    />
  );
};
