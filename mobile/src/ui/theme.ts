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

// ── Chart colours ───────────────────────────────────────────────────────────

// Money in, money out, then the slices of a breakdown. Each set was checked for
// colour-blind readers in light and dark; keep the order, and check again if one changes.
const chartThemes = {
  ocean: { light: ['#257de0', '#f47230', '#00b894', '#f2a600', '#ee7fac'], dark: ['#338ced', '#e76624', '#00a888', '#d28e05', '#e24d8b'] },
  emerald: { light: ['#00a383', '#f47230', '#6a4ce2', '#f2a600', '#257de0'], dark: ['#00a888', '#e76624', '#9887ef', '#d28e05', '#338ced'] },
  violet: { light: ['#6a4ce2', '#f2a600', '#257de0', '#ee7fac', '#008a17'], dark: ['#9887ef', '#d28e05', '#338ced', '#e24d8b', '#0aac23'] },
} as const;
export type ChartTheme = keyof typeof chartThemes;
export type ChartStyle = 'bars' | 'lines' | 'area';
export const CHART_THEMES = [['ocean', 'Ocean'], ['emerald', 'Emerald'], ['violet', 'Violet']] as const satisfies readonly (readonly [ChartTheme, string])[];
export const CHART_STYLES = [['bars', 'Bars'], ['lines', 'Lines'], ['area', 'Area']] as const satisfies readonly (readonly [ChartStyle, string])[];

export const useChartLook = create<{ theme: ChartTheme; style: ChartStyle }>(() => ({ theme: 'ocean', style: 'bars' }));
export const setChartLook = (v: Partial<{ theme: ChartTheme; style: ChartStyle }>) => {
  useChartLook.setState(v);
  if (v.theme) void storage.set('chart_theme', v.theme);
  if (v.style) void storage.set('chart_style', v.style);
};
export const loadChartLook = async () => {
  const [t, s] = [await storage.get('chart_theme'), await storage.get('chart_style')];
  useChartLook.setState({ ...(t && t in chartThemes ? { theme: t as ChartTheme } : {}), ...(CHART_STYLES.some(([k]) => k === s) ? { style: s as ChartStyle } : {}) });
};
export function useChartColors(of?: ChartTheme): readonly string[] {
  const chosen = useChartLook((s) => s.theme);
  const { isDark } = useTheme();
  return chartThemes[of ?? chosen][isDark ? 'dark' : 'light'];
}
