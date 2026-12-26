import { router, useLocalSearchParams } from 'expo-router';
import { useGet } from '@/lib/api';
import { day } from '@/lib/format';
import { periodLabel, periodQuery, usePeriod } from '@/lib/period';
import type { ReportExpense } from '@/lib/types';
import { Amount, Card, Empty, Item, Load, Screen, T } from '@/ui/base';

/** The exact expenses behind a figure in the report. */
export default function ReportExpenses() {
  const { category } = useLocalSearchParams<{ category?: string }>();
  const p = usePeriod();
  const q = useGet<ReportExpense[]>('/reports/financial/expenses' + periodQuery(p) + (category ? `&category=${encodeURIComponent(category)}` : ''));
  const rows = q.data ?? [];
  return (
    <Screen title={category ?? 'All expenses'}>
      <T tone="dim">{periodLabel(p.preset)}, {p.basis === 'event' ? 'by event date' : 'by payment date'}, largest first</T>
      <Load q={q}>
        <Card flush>{rows.length ? rows.map((x, i) => <Item key={x.id} title={x.title} last={i === rows.length - 1} sub={[category ? null : x.category, x.event_name || 'Business expense', day(x.date)].filter(Boolean).join(' · ')} right={<Amount v={x.amount} />} onPress={() => router.push(`/expense-form?id=${x.id}`)} />) : <Empty icon="receipt-outline" title="No expenses" />}</Card>
      </Load>
    </Screen>
  );
}
