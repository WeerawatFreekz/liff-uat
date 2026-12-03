const API_URL = import.meta.env.VITE_API_URL ?? '';
const TOKEN_KEY = 'adminToken';

export type Phase = 'draft' | 'upcoming' | 'open' | 'full' | 'closed';
export type Status = 'draft' | 'open' | 'closed';

export interface Workspace {
  id: string;
  slug: string;
  name: string;
}

export interface Campaign {
  id: string;
  workspaceId: string;
  workspaceName: string;
  title: string;
  description: string;
  imageUrl: string;
  capacity: number;
  granted: number;
  queued: number;
  opensAt: string;
  closesAt: string;
  status: Status;
  phase: Phase;
  createdAt: string;
}

export interface Claim {
  queueNo: number;
  status: 'granted' | 'full' | 'rejected';
  name: string;
  phone: string;
  claimedAt: string;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

// The token lives only for this browser tab (sessionStorage), never in the URL.
export const getToken = () => sessionStorage.getItem(TOKEN_KEY) ?? '';
export const setToken = (t: string) => sessionStorage.setItem(TOKEN_KEY, t);
export const clearToken = () => sessionStorage.removeItem(TOKEN_KEY);

async function call<T>(method: string, path: string, body?: unknown, token = getToken()): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${API_URL}/v1/admin${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${token}`,
        ...(body ? { 'Content-Type': 'application/json' } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError(0, 'network', 'เชื่อมต่อ API ไม่ได้');
  }
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiError(res.status, data?.error ?? 'error', data?.message ?? `ผิดพลาด (${res.status})`);
  }
  return data as T;
}

export const api = {
  // A wrong token answers 404 (the admin API hides itself), so a successful
  // call here is how a token is checked.
  checkToken: (token: string) => call<Workspace[]>('GET', '/workspaces', undefined, token),
  workspaces: () => call<Workspace[]>('GET', '/workspaces'),
  campaigns: () => call<Campaign[]>('GET', '/campaigns'),
  create: (body: Record<string, unknown>) => call<{ id: string; workspaceId: string }>('POST', '/campaigns', body),
  update: (c: Pick<Campaign, 'id' | 'workspaceId'>, body: Record<string, unknown>) =>
    call<Campaign>('PATCH', `/workspaces/${c.workspaceId}/campaigns/${c.id}`, body),
  claims: (c: Pick<Campaign, 'id' | 'workspaceId'>, status: string) =>
    call<Claim[]>('GET', `/workspaces/${c.workspaceId}/campaigns/${c.id}/claims?status=${encodeURIComponent(status)}`),
};

const LIFF_ID = import.meta.env.VITE_LIFF_ID ?? '';

export function campaignLink(id: string): string {
  if (LIFF_ID) return `https://miniapp.line.me/${LIFF_ID}?c=${id}`;
  // Local / no LIFF ID: open the LIFF site directly (admin.x -> liff.x).
  return `${location.origin.replace('//admin', '//liff').replace(':5174', ':5173')}/?c=${id}`;
}
