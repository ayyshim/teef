/** Props every output renderer receives; each renderer reads only what it needs. */
export interface RendererProps {
  filePath: string;
  /** File text: source for markdown, code, JSON, CSV, HTML and SVG. */
  text: string;
  /** URL of the file bytes, for images, video, audio and PDF. */
  src?: string;
  /** Sibling CSS/JS of an HTML prototype, keyed by path relative to the HTML file. */
  assets?: Record<string, string>;
  /** Small canvas-card rendering: lighter typography and no pan/zoom. */
  compact?: boolean;
}
