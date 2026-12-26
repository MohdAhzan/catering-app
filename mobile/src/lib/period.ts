import { create } from 'zustand';
import { qs } from './api';

export const PRESETS = [
  ['today', 'Today'], ['yesterday', 'Yesterday'], ['this_week', 'This week'], ['last_week', 'Last week'],
  ['this_month', 'This month'], ['last_month', 'Last month'], ['this_year', 'This year'], ['last_year', 'Last year'],
] as const;

interface PeriodState { preset: string; from?: string; to?: string; basis: 'event' | 'transaction'; upcoming: boolean }

/** Shared by the dashboard and reports, so both always describe the same period. */
export const usePeriod = create<PeriodState>(() => ({ preset: 'this_month', basis: 'event', upcoming: false }));

export const periodQuery = (p: PeriodState) =>
  qs({
    ...(p.preset === 'custom' ? { from: p.from, to: p.to } : { preset: p.preset }),
    basis: p.basis, include_upcoming: p.basis === 'event' && p.upcoming,
  });

export const periodLabel = (preset: string) => PRESETS.find(([k]) => k === preset)?.[1] ?? 'Custom range';
