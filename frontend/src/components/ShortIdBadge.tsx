import React, { useEffect, useRef, useState } from 'react';
import { Check, Copy } from 'lucide-react';

interface ShortIdBadgeProps {
  tag: string;
  variant?: 'default' | 'sticky';
  className?: string;
}

function copyTextFallback(text: string): void {
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', '');
  textarea.style.position = 'fixed';
  textarea.style.opacity = '0';
  document.body.appendChild(textarea);
  textarea.select();
  try {
    document.execCommand('copy');
  } catch {
    // ignore clipboard fallback errors
  }
  document.body.removeChild(textarea);
}

export const ShortIdBadge: React.FC<ShortIdBadgeProps> = ({
  tag,
  variant = 'default',
  className = '',
}) => {
  const [copied, setCopied] = useState(false);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

  const handleCopy = (e: React.MouseEvent<HTMLButtonElement>) => {
    e.stopPropagation();
    e.preventDefault();
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      void navigator.clipboard.writeText(tag).catch(() => copyTextFallback(tag));
    } else {
      copyTextFallback(tag);
    }
    setCopied(true);
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
    }
    timerRef.current = window.setTimeout(() => {
      setCopied(false);
      timerRef.current = null;
    }, 1400);
  };

  const baseTone =
    variant === 'sticky'
      ? 'bg-black/8 dark:bg-white/12 hover:bg-black/14 dark:hover:bg-white/20 text-current border-black/10 dark:border-white/15'
      : 'bg-[#F2F0EB] dark:bg-[#1E2430] hover:bg-[#EAE7DF] dark:hover:bg-[#283040] text-[#5B6270] dark:text-[#A3B0C6] hover:text-[#14171F] dark:hover:text-[#F1F4F9] border-[#E5E2D9] dark:border-[#2C3548]';

  return (
    <button
      type="button"
      data-short-id={tag}
      onPointerDown={(e) => e.stopPropagation()}
      onMouseDown={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
      onClick={handleCopy}
      title={copied ? `Copied ${tag}` : `Copy ${tag} to mention in chat`}
      aria-label={copied ? `Copied ${tag}` : `Copy mention ID ${tag}`}
      className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md border font-mono text-[10px] leading-none tracking-tight transition-colors shrink-0 cursor-pointer select-none focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#E05A47]/60 ${
        copied
          ? 'bg-[#DCFCE7] dark:bg-[#132A1C] border-[#16A34A]/40 text-[#15803D] dark:text-[#4ADE80]'
          : baseTone
      } ${className}`}
    >
      <span>{tag}</span>
      {copied ? (
        <Check className="w-2.5 h-2.5 shrink-0" />
      ) : (
        <Copy className="w-2.5 h-2.5 shrink-0 opacity-65" />
      )}
    </button>
  );
};
