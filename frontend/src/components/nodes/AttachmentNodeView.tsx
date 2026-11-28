import React from 'react';
import { ExternalLink, FileText, Image as ImageIcon, Paperclip } from 'lucide-react';
import { AttachmentNode } from '../../types/board';
import { formatBytes, formatMentionTag, getShortId } from '../../lib/shortId';
import { ShortIdBadge } from '../ShortIdBadge';

interface AttachmentNodeViewProps {
  node: AttachmentNode;
  selected: boolean;
}

export const AttachmentNodeView: React.FC<AttachmentNodeViewProps> = ({
  node,
  selected,
}) => {
  const shortTag = formatMentionTag('a', getShortId(node, 'attachment'));
  const isImage = Boolean(node.mimeType?.startsWith('image/'));
  const isText = Boolean(node.text && node.text.trim().length > 0);

  return (
    <div
      className={`h-full w-full rounded-xl bg-white dark:bg-[#171B24] border flex flex-col justify-between p-3.5 shadow-[0_2px_10px_rgba(15,18,24,0.05)] dark:shadow-[0_4px_16px_rgba(0,0,0,0.3)] transition-colors duration-150 ${
        selected
          ? 'border-[#E05A47] ring-2 ring-[#E05A47]/20'
          : 'border-[#E5E2D9] dark:border-[#283040]'
      }`}
    >
      <div className="space-y-2 min-h-0 flex-1 flex flex-col">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            {isImage ? (
              <ImageIcon className="w-3.5 h-3.5 text-[#7C3AED] dark:text-[#A78BFA] shrink-0" />
            ) : isText ? (
              <FileText className="w-3.5 h-3.5 text-[#2563EB] dark:text-[#60A5FA] shrink-0" />
            ) : (
              <Paperclip className="w-3.5 h-3.5 text-[#E05A47] shrink-0" />
            )}
            <span
              title={node.title}
              className="font-mono text-xs font-medium text-[#14171F] dark:text-[#F1F4F9] truncate"
            >
              {node.title || 'Attachment'}
            </span>
          </div>
          <ShortIdBadge tag={shortTag} />
        </div>

        {isImage && node.downloadUrl ? (
          <div className="flex-1 min-h-0 rounded-lg overflow-hidden border border-[#ECEAE3] dark:border-[#232A38] bg-[#FAF9F7] dark:bg-[#0F1218] flex items-center justify-center">
            <img
              src={node.downloadUrl}
              alt={node.title}
              className="max-h-full max-w-full object-contain"
              loading="lazy"
            />
          </div>
        ) : isText ? (
          <p className="text-[11px] leading-snug text-[#5B6270] dark:text-[#94A0B8] line-clamp-3 break-words flex-1">
            {node.text}
          </p>
        ) : (
          <p className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate flex-1">
            {node.summary || node.mimeType || 'Attached file'}
          </p>
        )}
      </div>

      <div
        onPointerDown={(e) => e.stopPropagation()}
        className="pt-2 mt-1.5 border-t border-[#ECEAE3] dark:border-[#232A38] flex items-center justify-between gap-2 text-[10.5px] text-[#5B6270] dark:text-[#94A0B8]"
      >
        <span className="font-mono truncate">
          {node.mimeType || 'file'}
          {typeof node.sizeBytes === 'number' && node.sizeBytes > 0
            ? ` · ${formatBytes(node.sizeBytes)}`
            : ''}
        </span>
        {node.downloadUrl && (
          <a
            href={node.downloadUrl}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 font-medium text-[#E05A47] hover:underline shrink-0"
          >
            <span>Open</span>
            <ExternalLink className="w-2.5 h-2.5" />
          </a>
        )}
      </div>
    </div>
  );
};
