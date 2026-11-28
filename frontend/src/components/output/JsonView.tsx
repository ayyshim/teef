import React, { useMemo, useState } from 'react';
import { ChevronRight } from 'lucide-react';
import { CodeView } from './CodeView';
import type { RendererProps } from './types';

const MAX_ENTRIES = 500;

export const JsonView: React.FC<RendererProps> = (props) => {
  const parsed = useMemo(() => {
    try {
      return { value: JSON.parse(props.text) as unknown };
    } catch {
      return null;
    }
  }, [props.text]);

  // Invalid or partial JSON can't be a tree, so show the highlighted source instead.
  if (!parsed) return <CodeView {...props} />;

  return (
    <div className="font-mono text-[11px] leading-[1.7] text-[#14171F] dark:text-[#E2E8F0]">
      <JsonNode value={parsed.value} depth={0} />
    </div>
  );
};

function valueTone(value: unknown): string {
  if (typeof value === 'string') return 'text-[#0A3069] dark:text-[#A5D6FF]';
  if (typeof value === 'number') return 'text-[#0550AE] dark:text-[#79C0FF]';
  return 'text-[#CF222E] dark:text-[#FF7B72]';
}

const JsonNode: React.FC<{ label?: string; value: unknown; depth: number }> = ({
  label,
  value,
  depth,
}) => {
  const [open, setOpen] = useState(depth < 2);
  const key = label !== undefined && (
    <span className="text-[#8250DF] dark:text-[#D2A8FF]">{label}: </span>
  );

  if (value === null || typeof value !== 'object') {
    return (
      <div className="pl-3.5 break-all">
        {key}
        <span className={valueTone(value)}>{JSON.stringify(value)}</span>
      </div>
    );
  }

  const isArray = Array.isArray(value);
  const entries: [string, unknown][] = isArray
    ? value.map((v, i) => [String(i), v])
    : Object.entries(value);
  const [openBrace, closeBrace] = isArray ? ['[', ']'] : ['{', '}'];

  return (
    <div>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-0.5 text-left cursor-pointer hover:opacity-80"
      >
        <ChevronRight
          className={`w-3 h-3 shrink-0 text-[#8D93A0] transition-transform ${open ? 'rotate-90' : ''}`}
        />
        {key}
        {openBrace}
        {!open && (
          <span className="text-[#8D93A0]">
            {' '}
            {entries.length} {isArray ? 'items' : 'keys'} {closeBrace}
          </span>
        )}
      </button>
      {open && (
        <>
          <div className="ml-1.5 pl-2 border-l border-[#ECEAE3] dark:border-[#232A38]">
            {entries.slice(0, MAX_ENTRIES).map(([k, v]) => (
              <JsonNode key={k} label={k} value={v} depth={depth + 1} />
            ))}
            {entries.length > MAX_ENTRIES && (
              <div className="pl-3.5 text-[#8D93A0]">… {entries.length - MAX_ENTRIES} more</div>
            )}
          </div>
          <div className="pl-3.5">{closeBrace}</div>
        </>
      )}
    </div>
  );
};
