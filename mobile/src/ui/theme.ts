import { useColorScheme } from 'react-native';
import { create } from 'zustand';
import { storage } from '@/lib/storage';

// Teal ink carries the brand, marigold marks the one main action on a screen.
// Green and red are reserved for money, so profit and loss always stand out.
const light = {
  bg: '#F2F5F5', card: '#FFFFFF', sunken: '#E8EDED', line: '#DCE3E3', off: '#C3CED0', text: '#12282D', dim: '#5B6E73',
  brand: '#14424A', brandSoft: '#DDEAEC', onBrand: '#FFFFFF', action: '#F2A21B', onAction: '#2A1A00',
  good: '#13774A', goodSoft: '#DCF1E6', bad: '#B93227', badSoft: '#FAE4E1', warn: '#8A5A00', warnSoft: '#FCEFD3', shade: 'rgba(8,24,28,0.45)',
};
const dark: typeof light = {
  bg: '#0B1518', card: '#132126', sunken: '#1C2D33', line: '#263A41', off: '#4A626A', text: '#E9F1F2', dim: '#96AAB0',
  brand: '#7CC4CF', brandSoft: '#1D3B42', onBrand: '#07191D', action: '#F2A21B', onAction: '#2A1A00',
  good: '#5CCB97', goodSoft: '#143527', bad: '#F08A7E', badSoft: '#3E1F1C', warn: '#F0BE62', warnSoft: '#3A2D12', shade: 'rgba(0,0,0,0.6)',
};
export type Colors = typeof light;
export type Mode = 'system' | 'light' | 'dark';

export const useMode = create<{ mode: Mode }>(() => ({ mode: 'system' }));
export const setMode = (mode: Mode) => {
  useMode.setState({ mode });
  void storage.set('theme', mode);
};
export const loadMode = async () => {
  const m = await storage.get('theme');
  if (m === 'light' || m === 'dark') useMode.setState({ mode: m });
};

export function useTheme(): { c: Colors; isDark: boolean } {
  const system = useColorScheme();
  const mode = useMode((s) => s.mode);
  const isDark = mode === 'system' ? system === 'dark' : mode === 'dark';
  return { c: isDark ? dark : light, isDark };
}

export const gap = { xs: 4, s: 8, m: 12, l: 16, xl: 24 };
export const radius = { s: 10, m: 14, l: 20 };
/** Smallest comfortable touch target on both platforms. */
export const TAP = 48;
/** Keeps lines readable on tablets. */
export const MAX_WIDTH = 720;
