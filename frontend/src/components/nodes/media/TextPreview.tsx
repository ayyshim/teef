import React from 'react';
import { outputKind } from '../../../lib/output/registry';
import { CodeView } from '../../output/CodeView';
import { CsvView } from '../../output/CsvView';
import { JsonView } from '../../output/JsonView';
import { MarkdownView } from '../../output/MarkdownView';
import '../../output/output.css';

interface TextPreviewProps {
  filePath: string;
  text: string;
  compact?: boolean;
}

/**
 * Picks the pod-output renderer for a file's text. This module is lazy-loaded (marked, DOMPurify
 * and highlight.js are heavy). HTML is shown as code, never rendered live.
 */
const TextPreview: React.FC<TextPreviewProps> = ({ filePath, text, compact }) => {
  const props = { filePath, text, compact };
  switch (outputKind(filePath)) {
    case 'markdown':
      return <MarkdownView {...props} />;
    case 'json':
      return <JsonView {...props} />;
    case 'csv':
      return <CsvView {...props} />;
    case 'html':
    case 'code':
      return <CodeView {...props} />;
    default:
      return (
        <div
          className={`whitespace-pre-wrap break-words leading-relaxed text-[#1E2430] dark:text-[#E2E8F0] ${
            compact ? 'text-xs' : 'text-[13px]'
          }`}
        >
          {text}
        </div>
      );
  }
};

export default TextPreview;
