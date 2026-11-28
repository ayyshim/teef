import type { BrowserInput, BrowserSession } from '../../types/browser';

// Typed client for the browser takeover API. Endpoints are a stub guess
// until backend/API_CONTRACT.md documents them.
export interface BrowserClient {
  takeover(podId: string): Promise<BrowserSession>;
  handBack(podId: string): Promise<BrowserSession>;
  sendInput(podId: string, input: BrowserInput): Promise<void>;
}

type Fetcher = (path: string, init?: RequestInit) => Promise<Response>;

export function createBrowserClient(
  workspaceId: string,
  fetcher: Fetcher = (p, i) => fetch(p, { credentials: 'include', ...i })
): BrowserClient {
  const base = (podId: string) =>
    `/api/workspaces/${encodeURIComponent(workspaceId)}/browser/${encodeURIComponent(podId)}`;

  const post = async (path: string, body?: unknown): Promise<Response> => {
    const res = await fetcher(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!res.ok) {
      let msg = `Request failed (${res.status})`;
      try {
        const data = (await res.json()) as { error?: string };
        if (data.error) msg = data.error;
      } catch {
        // keep default message
      }
      throw new Error(msg);
    }
    return res;
  };

  return {
    takeover: async (podId) => (await post(`${base(podId)}/takeover`)).json(),
    handBack: async (podId) => (await post(`${base(podId)}/handback`)).json(),
    sendInput: async (podId, input) => {
      await post(`${base(podId)}/input`, input);
    },
  };
}
