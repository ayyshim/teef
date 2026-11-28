import React, { useEffect, useRef, useState } from 'react';
import { Minus, Plus, RotateCcw } from 'lucide-react';
import type { RendererProps } from './types';

interface View {
  x: number;
  y: number;
  scale: number;
}

const MIN_SCALE = 0.2;
const MAX_SCALE = 8;
const RESET: View = { x: 0, y: 0, scale: 1 };

/** Zooms to `nextScale` while keeping the point (px, py), relative to the view center, fixed. */
function zoomAt(v: View, nextScale: number, px: number, py: number): View {
  const scale = Math.min(MAX_SCALE, Math.max(MIN_SCALE, nextScale));
  const k = scale / v.scale;
  return { scale, x: px - (px - v.x) * k, y: py - (py - v.y) * k };
}

export const ImageView: React.FC<RendererProps> = ({ filePath, src, compact }) => {
  if (!src) return null;
  if (compact) {
    return (
      <img
        src={src}
        alt={filePath}
        draggable={false}
        className="block max-w-full max-h-[220px] mx-auto object-contain"
      />
    );
  }
  return <PanZoomImage src={src} alt={filePath} />;
};

const PanZoomImage: React.FC<{ src: string; alt: string }> = ({ src, alt }) => {
  const boxRef = useRef<HTMLDivElement>(null);
  const dragRef = useRef<{ x: number; y: number } | null>(null);
  const [view, setView] = useState<View>(RESET);

  // React wheel listeners are passive, so zoom-to-cursor needs a native listener to preventDefault.
  useEffect(() => {
    const box = boxRef.current;
    if (!box) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = box.getBoundingClientRect();
      const px = e.clientX - rect.left - rect.width / 2;
      const py = e.clientY - rect.top - rect.height / 2;
      const delta = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaY;
      setView((v) => zoomAt(v, v.scale * Math.exp(-delta * 0.002), px, py));
    };
    box.addEventListener('wheel', onWheel, { passive: false });
    return () => box.removeEventListener('wheel', onWheel);
  }, []);

  const zoomBy = (factor: number) => setView((v) => zoomAt(v, v.scale * factor, 0, 0));
  const endDrag = () => {
    dragRef.current = null;
  };
  const buttonClass =
    'p-1.5 rounded-md hover:bg-[#F2F0EB] dark:hover:bg-[#232A38] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer';

  return (
    <div className="relative h-[60vh] min-h-[320px] rounded-lg overflow-hidden border border-[#E5E2D9] dark:border-[#283040] bg-[#F7F6F3] dark:bg-[#0F1218]">
      <div
        ref={boxRef}
        onPointerDown={(e) => {
          dragRef.current = { x: e.clientX, y: e.clientY };
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          const last = dragRef.current;
          if (!last) return;
          dragRef.current = { x: e.clientX, y: e.clientY };
          setView((v) => ({ ...v, x: v.x + e.clientX - last.x, y: v.y + e.clientY - last.y }));
        }}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        onDoubleClick={() => setView(RESET)}
        className="absolute inset-0 flex items-center justify-center cursor-grab active:cursor-grabbing touch-none select-none"
      >
        <img
          src={src}
          alt={alt}
          draggable={false}
          className="max-w-full max-h-full"
          style={{ transform: `translate(${view.x}px, ${view.y}px) scale(${view.scale})` }}
        />
      </div>
      <div className="absolute bottom-2 right-2 flex items-center gap-0.5 p-0.5 rounded-lg border border-[#E5E2D9] dark:border-[#283040] bg-white/90 dark:bg-[#141821]/90 text-[#5B6270] dark:text-[#94A0B8]">
        <button type="button" onClick={() => zoomBy(1 / 1.25)} aria-label="Zoom out" className={buttonClass}>
          <Minus className="w-3.5 h-3.5" />
        </button>
        <span className="w-11 text-center text-[11px] font-mono-tabular">
          {Math.round(view.scale * 100)}%
        </span>
        <button type="button" onClick={() => zoomBy(1.25)} aria-label="Zoom in" className={buttonClass}>
          <Plus className="w-3.5 h-3.5" />
        </button>
        <button type="button" onClick={() => setView(RESET)} aria-label="Reset view" className={buttonClass}>
          <RotateCcw className="w-3.5 h-3.5" />
        </button>
      </div>
    </div>
  );
};
