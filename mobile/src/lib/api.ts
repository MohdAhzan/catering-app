import { QueryClient, useInfiniteQuery, useMutation, useQuery } from '@tanstack/react-query';
import Constants from 'expo-constants';
import { create } from 'zustand';
import { storage } from './storage';
import type { List, Lookups, Me, Session } from './types';

// In development the phone finds the API on the same computer that serves the
// app. Release builds must set EXPO_PUBLIC_API_URL.
const devHost = Constants.expoConfig?.hostUri?.split(':')[0] ?? 'localhost';
const API = (process.env.EXPO_PUBLIC_API_URL ?? `http://${devHost}:8080`).replace(/\/$/, '') + '/api/v1';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { staleTime: 15_000, retry: (n, e) => !(e instanceof ApiError && e.status > 0) && n < 2 },
  },
});

// ── Session ─────────────────────────────────────────────────────────────────

interface SessionState { ready: boolean; user: Me | null; can: (...perms: string[]) => boolean }
export const useSession = create<SessionState>(() => ({ ready: false, user: null, can: () => false }));
const setUser = (user: Me | null) =>
  useSession.setState({ ready: true, user, can: (...p) => !!user && p.every((x) => user.permissions.includes(x)) });

let access: string | null = null;
const KEY = 'refresh_token';

async function keep(s: Session) {
  access = s.access_token;
  await storage.set(KEY, s.refresh_token);
  setUser(s.user);
}

async function drop() {
  access = null;
  await storage.remove(KEY);
  // Only on an actual sign-out: clearing makes mounted queries fetch again.
  if (useSession.getState().user) queryClient.clear();
  setUser(null);
}

/** How many requests are taking unusually long; the app shows a note while any are. */
export const useSlow = create<{ n: number }>(() => ({ n: 0 }));
const addSlow = (d: number) => useSlow.setState((s) => ({ n: s.n + d }));

// Free hosting puts an idle server to sleep, and waking it takes about a minute.
const PATIENCE = 100_000;

async function call(path: string, init: RequestInit = {}): Promise<Response> {
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), PATIENCE);
  let slow = false;
  const note = setTimeout(() => { slow = true; addSlow(1); }, 5_000);
  try {
    return await fetch(API + path, { ...init, signal: abort.signal, headers: { ...init.headers, ...(access ? { Authorization: `Bearer ${access}` } : {}) } });
  } catch {
    throw new ApiError(0, "Can't reach the server. Check your connection and try again.");
  } finally {
    clearTimeout(timer);
    clearTimeout(note);
    if (slow) addSlow(-1);
  }
}

async function fail(r: Response): Promise<never> {
  const b = await r.json().catch(() => null);
  throw new ApiError(r.status, b?.error?.message ?? 'Something went wrong. Please try again.');
}

const post = (path: string, body: unknown) =>
  call(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });

// Several requests can find the token expired together; they share one refresh.
let refreshing: Promise<boolean> | null = null;
function refresh(): Promise<boolean> {
  refreshing ??= (async () => {
    const token = await storage.get(KEY);
    if (!token) return false;
    const r = await post('/auth/refresh', { refresh_token: token });
    if (r.status === 401) {
      await drop();
      return false;
    }
    if (!r.ok) return fail(r); // server trouble is no reason to sign anyone out
    await keep(await r.json());
    return true;
  })().finally(() => { refreshing = null; });
  return refreshing;
}

export async function request(path: string, init?: RequestInit): Promise<Response> {
  let r = await call(path, init);
  if (r.status === 401 && (await refresh())) r = await call(path, init);
  if (r.status === 401) await drop();
  return r.ok ? r : fail(r);
}

export async function login(email: string, password: string) {
  const r = await post('/auth/login', { email, password });
  if (!r.ok) return fail(r);
  queryClient.clear();
  await keep(await r.json());
}

export async function logout() {
  const token = await storage.get(KEY);
  if (token) await post('/auth/logout', { refresh_token: token }).catch(() => {});
  await drop();
}

/** Called once at launch. Returns false if the server can't be reached. */
export async function restore(): Promise<boolean> {
  try {
    if (!(await refresh())) setUser(null);
    return true;
  } catch {
    return false;
  }
}

/** Address and header for files, which are private like everything else. */
export const fileSource = async (path: string) => {
  if (!access) await refresh();
  return { uri: API + path, headers: { Authorization: `Bearer ${access}` } };
};

// ── Data hooks ──────────────────────────────────────────────────────────────

const getJSON = async <T>(path: string): Promise<T> => (await request(path)).json();

export const useGet = <T>(path: string | null | false) =>
  useQuery({ queryKey: [path], queryFn: () => getJSON<T>(path as string), enabled: !!path });

/** A paged list; `rows` grows as the person scrolls. */
export function useList<T>(path: string | null) {
  const size = 40;
  const q = useInfiniteQuery({
    queryKey: ['list', path],
    enabled: !!path,
    initialPageParam: 1,
    queryFn: ({ pageParam }) => getJSON<List<T>>(`${path}${path!.includes('?') ? '&' : '?'}page=${pageParam}&limit=${size}`),
    getNextPageParam: (last, all) => (all.length * size < last.total ? all.length + 1 : undefined),
  });
  return { ...q, rows: q.data?.pages.flatMap((p) => p.data) ?? [], total: q.data?.pages[0]?.total ?? 0, sum: q.data?.pages[0]?.sum };
}

export const useLookups = () => useGet<Lookups>('/lookups').data;

export const send = async <T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> => {
  const r = await request(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });
  return r.status === 204 ? (undefined as T) : r.json();
};

/**
 * Runs a change, then refreshes everything on screen. Totals depend on almost
 * every record, so refetching what is visible is simpler and never wrong.
 */
export function useSave<A extends unknown[], T>(fn: (...args: A) => Promise<T>) {
  const m = useMutation({ mutationFn: (args: A) => fn(...args), onSettled: () => queryClient.invalidateQueries() });
  return { busy: m.isPending, run: (...args: A) => m.mutateAsync(args) };
}

export const qs = (o: Record<string, string | number | boolean | undefined | null>) => {
  const p = Object.entries(o).filter(([, v]) => v !== undefined && v !== null && v !== '' && v !== false);
  return p.length ? '?' + p.map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`).join('&') : '';
};
