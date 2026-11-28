import React from 'react';
import { setImageRatio } from '../../../lib/imageNode';
import type { MediaBodyProps } from './types';

export const VideoBody: React.FC<MediaBodyProps> = ({ node, url, caption, onLoad, onError }) => (
  <video
    src={url}
    aria-label={caption}
    controls
    preload="metadata"
    playsInline
    onLoadedMetadata={(e) => {
      setImageRatio(node.id, e.currentTarget.videoWidth, e.currentTarget.videoHeight);
      onLoad();
    }}
    onError={() => onError()}
    className="h-full w-full object-contain bg-black"
  />
);
