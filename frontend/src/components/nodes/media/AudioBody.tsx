import React from 'react';
import { Music } from 'lucide-react';
import type { MediaBodyProps } from './types';

export const AudioBody: React.FC<MediaBodyProps> = ({ url, caption, onLoad, onError }) => (
  <div className="h-full w-full flex flex-col items-center justify-center gap-3 px-4">
    <Music aria-hidden="true" className="w-7 h-7 text-[#8A91A0] dark:text-[#6B778F]" />
    <p className="max-w-full text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] truncate">{caption}</p>
    <audio
      src={url}
      aria-label={caption}
      controls
      preload="metadata"
      onLoadedMetadata={onLoad}
      onError={() => onError()}
      className="w-full max-w-[320px]"
    />
  </div>
);
