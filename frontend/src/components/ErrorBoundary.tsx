import React from 'react';

interface State {
  error: Error | null;
}

export class ErrorBoundary extends React.Component<{ children: React.ReactNode }, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  render() {
    if (this.state.error) {
      return (
        <div className="h-screen w-screen flex items-center justify-center p-6 bg-[#F6F5F1] dark:bg-[#0E1117] text-[#14171F] dark:text-[#EEF2F7]">
          <div className="max-w-md w-full rounded-2xl bg-white dark:bg-[#151922] border border-[#E5E2D9] dark:border-[#252C3B] p-6 space-y-3 shadow-lg">
            <h1 className="font-display text-base font-semibold">Something went wrong</h1>
            <p className="text-xs font-mono text-[#B91C1C] dark:text-[#FCA5A5] break-words">
              {this.state.error.message}
            </p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="px-3.5 py-2 rounded-lg bg-[#E05A47] hover:bg-[#C94937] text-white text-xs font-medium cursor-pointer"
            >
              Reload Workspace
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}
