import React, { useMemo } from 'react';
import { Maximize2 } from 'lucide-react';
import type { CanvasNode, DiffNode } from '../../types/board';
import { prototypeAssets } from '../../lib/output/formats';
import { fileExtension, outputKind, outputText, type OutputKind } from '../../lib/output/registry';
import { CodeView } from './CodeView';
import { CsvView } from './CsvView';
import { HtmlPreview } from './HtmlPreview';
import { ImageView } from './ImageView';
import { JsonView } from './JsonView';
import { MarkdownView } from './MarkdownView';
import { AudioView, PdfView, VideoView } from './MediaView';
import type { RendererProps } from './types';
import './output.css';

const TextView: React.FC<RendererProps> = ({ text, compact }) => (
  <div
    className={`whitespace-pre-wrap break-words leading-relaxed text-[#1E2430] dark:text-[#E2E8F0] ${
      compact ? 'text-xs' : 'text-[13px]'
    }`}
  >
    {text}
  </div>
);

/** Renderer registry: the renderer for each output kind (see lib/output/registry for kind detection). */
const RENDERERS: Record<OutputKind, React.FC<RendererProps>> = {
  markdown: MarkdownView,
  code: CodeView,
  json: JsonView,
  csv: CsvView,
  html: HtmlPreview,
  image: ImageView,
  video: VideoView,
  audio: AudioView,
  pdf: PdfView,
  text: TextView,
};

/** Kinds rendered from file bytes (`src`); every other kind renders from text. */
const BINARY_KINDS = new Set<OutputKind>(['image', 'video', 'audio', 'pdf']);

/** Kinds too heavy for a canvas card; the card offers to open the full viewer instead. */
const CARD_PLACEHOLDERS: Partial<Record<OutputKind, string>> = {
  html: 'prototype',
  video: 'video',
  audio: 'audio',
  pdf: 'PDF',
};

interface OutputViewProps extends RendererProps {
  /** Text holds only the changed sections of the file. */
  partial?: boolean;
  /** Opens the full viewer from a compact card placeholder. */
  onOpen?: () => void;
}

export const OutputView: React.FC<OutputViewProps> = ({ partial, onOpen, ...props }) => {
  const kind = outputKind(props.filePath);
  // SVG is text, so it previews without a file URL.
  const src =
    props.src ??
    (fileExtension(props.filePath) === 'svg' && props.text
      ? `data:image/svg+xml;charset=utf-8,${encodeURIComponent(props.text)}`
      : undefined);
  const hasContent = BINARY_KINDS.has(kind) ? Boolean(src) : props.text.trim() !== '';

  if (!hasContent) {
    return (
      <p className="text-xs text-[#8D93A0] dark:text-[#6B778F]">
        No preview is available for this output yet.
      </p>
    );
  }

  const placeholder = props.compact ? CARD_PLACEHOLDERS[kind] : undefined;
  if (placeholder) {
    return (
      <button
        type="button"
        onClick={onOpen}
        className="w-full min-h-[120px] flex flex-col items-center justify-center gap-1.5 rounded-lg text-xs text-[#5B6270] dark:text-[#94A0B8] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
      >
        <Maximize2 className="w-4 h-4" />
        Open {placeholder} preview
      </button>
    );
  }

  const Renderer = RENDERERS[kind];
  return (
    <>
      {partial && (
        <p className="mb-2 text-[11px] text-[#B45309] dark:text-[#FBBF24]">
          Only the changed sections were captured, so this preview may be incomplete.
        </p>
      )}
      <Renderer {...props} src={src} />
    </>
  );
};

interface OutputPreviewProps {
  output: DiffNode;
  /** Board nodes, used to find the sibling CSS/JS of an HTML prototype. */
  siblings?: CanvasNode[];
  compact?: boolean;
  onOpen?: () => void;
}

/** Renders a pod output (diff node) by its file type. */
export const OutputPreview: React.FC<OutputPreviewProps> = ({ output, siblings, compact, onOpen }) => {
  const { text, partial } = useMemo(() => outputText(output.lines), [output.lines]);
  const assets = useMemo(() => {
    if (!siblings || outputKind(output.filePath) !== 'html') return undefined;
    const files = siblings
      .filter((n): n is DiffNode => n.type === 'diff' && n.workingDir === output.workingDir)
      .map((n) => ({ filePath: n.filePath, text: outputText(n.lines).text }));
    return prototypeAssets(output.filePath, files);
  }, [output.filePath, output.workingDir, siblings]);

  return (
    <OutputView
      filePath={output.filePath}
      text={text}
      partial={partial}
      assets={assets}
      compact={compact}
      onOpen={onOpen}
    />
  );
};
