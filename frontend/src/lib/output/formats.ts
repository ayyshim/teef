/** Parses CSV/TSV with RFC 4180 quoting (escaped quotes, CRLF, newlines in quotes). Blank lines are skipped. */
export function parseCsv(text: string, delimiter = ','): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let quoted = false;

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (quoted) {
      if (ch !== '"') field += ch;
      else if (text[i + 1] === '"') {
        field += '"';
        i++;
      } else quoted = false;
    } else if (ch === '"' && field === '') {
      quoted = true;
    } else if (ch === delimiter) {
      row.push(field);
      field = '';
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i++;
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
    } else {
      field += ch;
    }
  }
  row.push(field);
  rows.push(row);
  return rows.filter((r) => r.length > 1 || r[0] !== '');
}

/**
 * Sibling CSS/JS files keyed by path relative to the HTML file's folder, so a
 * multi-file prototype can render inside a single sandboxed document.
 */
export function prototypeAssets(
  htmlPath: string,
  files: { filePath: string; text: string }[]
): Record<string, string> {
  const dir = htmlPath.slice(0, htmlPath.lastIndexOf('/') + 1);
  const assets: Record<string, string> = {};
  for (const f of files) {
    if (f.filePath.startsWith(dir) && /\.(css|m?js)$/i.test(f.filePath)) {
      assets[f.filePath.slice(dir.length)] = f.text;
    }
  }
  return assets;
}

const ASSET_REF = /(<(?:script|link)\b[^>]*?\b(?:src|href)\s*=\s*)(["'])([^"']+)\2/gi;

// Previews may load CDN scripts, styles and images, but can't fetch/XHR/WebSocket anywhere.
const PREVIEW_CSP = `<meta http-equiv="Content-Security-Policy" content="connect-src 'none'">`;

/** Builds the srcdoc for a sandboxed HTML prototype: local CSS/JS refs become data URLs. */
export function prototypeDoc(html: string, assets: Record<string, string> = {}): string {
  const linked = html.replace(ASSET_REF, (match, prefix: string, quote: string, ref: string) => {
    const key = ref.replace(/[?#].*$/, '').replace(/^\.\//, '');
    if (!Object.hasOwn(assets, key)) return match;
    const type = key.endsWith('.css') ? 'text/css' : 'text/javascript';
    const data = encodeURIComponent(assets[key]).replace(/'/g, '%27');
    return `${prefix}${quote}data:${type};charset=utf-8,${data}${quote}`;
  });
  const doctype = /^\s*<!doctype[^>]*>/i.exec(linked)?.[0] ?? '';
  return doctype + PREVIEW_CSP + linked.slice(doctype.length);
}
