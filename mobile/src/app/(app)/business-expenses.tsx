import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { qs, useGet, useList, useLookups } from '@/lib/api';
import { day, inr, label } from '@/lib/format';
import type { Expense, Recurring } from '@/lib/types';
import { Amount, Button, Card, Empty, Item, ListScreen, Load, Screen, T } from '@/ui/base';
import { Chips, Segments } from '@/ui/inputs';
import { ExpenseRow, useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

export default function BusinessExpenses() {
  const can = useCan();
  const [tab, setTab] = useState<'list' | 'repeat'>('list');
  const [cat, setCat] = useState('all');
  const cats = useLookups()?.expense_categories.filter((c) => c.is_active && c.scope !== 'event') ?? [];
  const q = useList<Expense>('/expenses?scope=business' + qs(cat === 'unpaid' ? { unpaid: true } : cat === 'all' ? {} : { category_id: cat }).replace('?', '&'));
  const rec = useGet<Recurring[]>(tab === 'repeat' && '/recurring-expenses');
  const tabs = <Segments options={[['list', 'Expenses'], ['repeat', 'Repeating']]} value={tab} onChange={setTab} />;
  const manage = can('business_expenses.manage');
  if (tab === 'repeat') {
    return (
      <Screen title="Business expenses" footer={manage ? <Button kind="action" icon="add" title="Add repeating expense" onPress={() => router.push('/recurring-form')} /> : undefined}>
        <View style={{ gap: gap.m }}>{tabs}<T kind="small" tone="dim">Each one is added by itself on its due date as a bill to pay. Open the bill and turn on “Already paid” once you pay it.</T></View>
        <Load q={rec}><Card flush>{rec.data?.length ? rec.data.map((r, i) => <Item key={r.id} icon="repeat" title={r.title} dim={!r.is_active} last={i === rec.data!.length - 1} sub={r.is_active ? `${label(r.frequency)} · next ${day(r.next_due)}` : 'Paused'} right={<Amount v={r.amount} />} onPress={manage ? () => router.push(`/recurring-form?id=${r.id}`) : undefined} />) : <Empty icon="repeat" title="Nothing repeating yet" body="Good for rent, salaries, internet and subscriptions." />}</Card></Load>
      </Screen>
    );
  }
  return (
    <ListScreen title="Business expenses" q={q} id={(x) => x.id} row={(x, last) => <ExpenseRow x={x} last={last} />}
      top={<>{tabs}<Chips options={[['all', 'All'], ['unpaid', 'Not paid'], ...cats.map((c) => [c.id, c.name] as const)]} value={cat} onChange={setCat} />{q.total ? <T kind="small" tone="dim" num>{q.total} expenses, {inr(q.sum)}</T> : null}</>}
      empty={<Empty icon="business-outline" title="No business expenses" body="Costs that don't belong to one event, such as rent and salaries." />}
      footer={manage ? <Button kind="action" icon="add" title="Add business expense" onPress={() => router.push('/expense-form?business=1')} /> : undefined} />
  );
}
