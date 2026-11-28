import React from 'react';
import type { RendererProps } from './types';

export const VideoView: React.FC<RendererProps> = ({ src }) => (
  <video src={src} controls preload="metadata" className="block w-full max-h-[60vh] rounded-lg bg-black" />
);

export const AudioView: React.FC<RendererProps> = ({ src }) => (
  <audio src={src} controls preload="metadata" className="w-full" />
);

export const PdfView: React.FC<RendererProps> = ({ filePath, src }) => (
  <object
    data={src}
    type="application/pdf"
    aria-label={filePath}
    className="block w-full h-[70vh] min-h-[360px] rounded-lg border border-[#E5E2D9] dark:border-[#283040]"
  >
    <a
      href={src}
      target="_blank"
      rel="noreferrer"
      className="text-xs text-[#2563EB] dark:text-[#60A5FA] underline"
    >
      Open {filePath}
    </a>
  </object>
);
