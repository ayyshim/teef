import React from 'react';
import { CheckCircle2, Info, AlertTriangle, X } from 'lucide-react';
import { ToastMessage } from '../types/board';

interface ToastStackProps {
  toasts: ToastMessage[];
  onDismiss: (id: string) => void;
}

export const ToastStack: React.FC<ToastStackProps> = ({ toasts, onDismiss }) => {
  if (toasts.length === 0) return null;

  return (
    <div className="fixed bottom-4 left-4 z-50 flex flex-col gap-2 pointer-events-none">
      {toasts.map((toast) => (
        <div
          key={toast.id}
          className="pointer-events-auto min-w-[240px] max-w-xs px-3.5 py-2.5 rounded-xl bg-white dark:bg-[#171B24] border border-[#E5E2D9] dark:border-[#283040] shadow-lg flex items-start gap-2.5"
        >
          {toast.tone === 'success' ? (
            <CheckCircle2 className="w-4 h-4 text-[#16A34A] dark:text-[#4ADE80] mt-0.5 shrink-0" />
          ) : toast.tone === 'warning' ? (
            <AlertTriangle className="w-4 h-4 text-[#D97706] dark:text-[#FBBF24] mt-0.5 shrink-0" />
          ) : (
            <Info className="w-4 h-4 text-[#5B6270] dark:text-[#94A0B8] mt-0.5 shrink-0" />
          )}
          <div className="flex-1 min-w-0">
            <div className="text-xs font-semibold text-[#14171F] dark:text-[#F1F4F9]">
              {toast.title}
            </div>
            {toast.detail && (
              <div className="text-[11px] text-[#5B6270] dark:text-[#94A0B8] truncate">
                {toast.detail}
              </div>
            )}
          </div>
          <button
            type="button"
            onClick={() => onDismiss(toast.id)}
            aria-label="Dismiss notification"
            className="text-[#8D93A0] hover:text-[#14171F] dark:hover:text-[#F1F4F9] cursor-pointer"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      ))}
    </div>
  );
};
