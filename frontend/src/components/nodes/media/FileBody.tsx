import React from 'react';
import { Download, File as FileIcon } from 'lucide-react';
import { formatBytes, mediaExtension } from '../../../lib/mediaNode';
import { imageRawUrl } from '../../../lib/imageNode';
import { useHeadProbe } from './useHeadProbe';
import type { MediaBodyProps } from './types';

/** Generic file card: name, type, size and a download action. No preview. */
export const FileBody: React.FC<MediaBodyProps> = ({ node, url, caption, onLoad, onError }) => {
  const size = useHeadProbe(url, onLoad, onError);
  const ext = mediaExtension(node.filePath);
  const meta = [ext ? `${ext} file` : 'File', size !== undefined ? formatBytes(size) : '']
    .filter(Boolean)
    .join(' · ');
  return (
    <div className="h-full w-full flex flex-col items-center justify-center gap-2 px-4 text-center">
      <FileIcon aria-hidden="true" className="w-8 h-8 text-[#8A91A0] dark:text-[#6B778F]" />
      <p
        title={node.filePath}
        className="max-w-full text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] break-all line-clamp-2"
      >
        {caption}
      </p>
      <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8]">{meta}</p>
      <a
        href={imageRawUrl(node.deviceId, node.filePath, true)}
        download
        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-[#E05A47] hover:bg-[#CC4B39] text-white text-xs font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/50 focus-visible:ring-offset-1 transition-colors"
      >
        <Download className="w-3.5 h-3.5" /> Download
      </a>
    </div>
  );
};
