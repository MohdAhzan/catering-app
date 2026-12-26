// Pieces that know about the business and appear on several pages.
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { useGet, useLookups, useSession } from '@/lib/api';
import { day, inr, isNeg, isZero, label, range, relativeDay } from '@/lib/format';
import { PRESETS, periodLabel, usePeriod } from '@/lib/period';
import type { EventView, Expense, Notice, Totals } from '@/lib/types';
import { Amount, Badge, Button, Icon, IconButton, Item, Row, T } from './base';
import { Chips, DateField } from './inputs';
import { Sheet } from './overlays';
import { gap, useTheme } from './theme';

export function Bell() {
  const n = useGet<{ data: Notice[]; unread: number }>('/notifications?limit=50').data?.unread;
  return <IconButton icon="notifications-outline" name="Notifications" badge={n} onPress={() => router.push('/notifications')} />;
}

export function EventRow({ e, last }: { e: EventView; last?: boolean }) {
  const today = useLookups()?.today;
  const f = e.financials;
  return (
    <Item title={e.name} last={last} onPress={() => router.push(`/event/${e.id}`)}
      sub={<View style={{ gap: 6 }}>
        <T kind="small" tone="dim" lines={1}>{[today ? relativeDay(e.event_date, today) : day(e.event_date), e.event_time, e.customer_name].filter(Boolean).join(' · ')}</T>
        <Row wrap><Badge v={e.status} />{f && f.payment_status !== 'nothing_due' && !['inquiry', 'quotation_pending'].includes(e.status) ? <Badge v={f.payment_status} /> : null}</Row>
      </View>}
      right={f ? <View style={{ alignItems: 'flex-end' }}><Amount v={f.net_revenue} /><T kind="small" num tone={isNeg(f.profit) ? 'bad' : 'dim'}>{f.is_actual ? 'Profit' : 'Est.'} {inr(f.profit)}</T></View> : undefined} />
  );
}

export function ExpenseRow({ x, last, showEvent }: { x: Expense; last?: boolean; showEvent?: string }) {
  return (
    <Item title={x.title} last={last} onPress={() => router.push(`/expense-form?id=${x.id}`)}
      sub={[x.category?.name !== x.title && x.category?.name, day(x.expense_date), showEvent, x.recorded_by_name].filter(Boolean).join(' · ')}
      right={<View style={{ alignItems: 'flex-end', gap: 3 }}>
        <Row style={{ gap: 5 }}>{x.attachments.length ? <Icon name="attach" size={16} /> : null}<Amount v={x.amount} /></Row>
        {x.paid_date ? null : <Badge v="unpaid" text="Not paid" />}
      </View>} />
  );
}

/** The period in use, as a button that opens every way to change it. */
export function PeriodButton({ from, to }: { from?: string; to?: string }) {
  const { c } = useTheme();
  const p = usePeriod();
  const [open, setOpen] = useState(false);
  const [a, setA] = useState<string | null>(null);
  const [b, setB] = useState<string | null>(null);
  const show = () => { setA(from ?? null); setB(to ?? null); setOpen(true); };
  return (
    <>
      <Pressable accessibilityRole="button" accessibilityLabel={`Period: ${periodLabel(p.preset)}. Change`} onPress={show}
        style={{ flexDirection: 'row', alignItems: 'center', gap: gap.s, alignSelf: 'flex-start', minHeight: 44, borderRadius: 22, paddingHorizontal: gap.l, backgroundColor: c.brandSoft }}>
        <Icon name="calendar-outline" size={17} color={c.brand} />
        <T tone="brand" kind="small" style={{ fontWeight: '600', fontSize: 14.5 }}>{periodLabel(p.preset)}{from && to ? ` · ${range(from, to)}` : ''}</T>
        <Icon name="chevron-down" size={15} color={c.brand} />
      </Pressable>
      <Sheet open={open} onClose={() => setOpen(false)} title="Show figures for">
        <Chips wrap options={PRESETS} value={p.preset as never} onChange={(k) => { usePeriod.setState({ preset: k }); setOpen(false); }} />
        <T kind="strong">Or choose dates</T>
        <Row style={{ gap: gap.m, alignItems: 'flex-start' }}>
          <View style={{ flex: 1 }}><DateField label="From" value={a} onChange={setA} max={b ?? undefined} /></View>
          <View style={{ flex: 1 }}><DateField label="To" value={b} onChange={setB} min={a ?? undefined} /></View>
        </Row>
        <Button title="Show these dates" disabled={!a || !b} onPress={() => { usePeriod.setState({ preset: 'custom', from: a!, to: b! }); setOpen(false); }} />
      </Sheet>
    </>
  );
}

/** The same figure for the period before, for comparison. */
export function Compared({ before, label: what }: { before: Totals; label: string }) {
  if (isZero(before.income) && isZero(before.total_expenses)) return <T kind="small" tone="dim">Nothing recorded in the period before ({what})</T>;
  return <T kind="small" tone="dim" num>{what} was {inr(before.net)}</T>;
}

export const useCan = () => useSession((s) => s.can);
export const methodOptions = (ms?: string[]) => (ms ?? []).map((m) => [m, label(m)] as const);
