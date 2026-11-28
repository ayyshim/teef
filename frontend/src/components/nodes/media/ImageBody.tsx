import React from 'react';
import { setImageRatio } from '../../../lib/imageNode';
import type { MediaBodyProps } from './types';

/** Image and SVG. SVG is only ever an <img> source: the browser runs no script in it. */
export const ImageBody: React.FC<MediaBodyProps & { loaded: boolean }> = ({
  node,
  url,
  caption,
  loaded,
  onLoad,
  onError,
}) => (
  <img
    src={url}
    alt={caption}
    loading="lazy"
    decoding="async"
    draggable={false}
    onLoad={(e) => {
      setImageRatio(node.id, e.currentTarget.naturalWidth, e.currentTarget.naturalHeight);
      onLoad();
    }}
    onError={() => onError()}
    className={`h-full w-full object-contain transition-opacity duration-150 ${
      loaded ? 'opacity-100' : 'opacity-0'
    }`}
  />
);
