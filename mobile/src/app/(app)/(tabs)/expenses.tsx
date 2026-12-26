import { router } from 'expo-router';
import { useState } from 'react';
import { qs, useList, useLookups } from '@/lib/api';
import { inr } from '@/lib/format';
import type { Expense } from '@/lib/types';
import { Button, Empty, IconButton, ListScreen, T } from '@/ui/base';
import { Chips, Search, useDebounced } from '@/ui/inputs';
import { ExpenseRow, useCan } from '@/ui/shared';

export default function Expenses() {
  const can = useCan();
  const [text, setText] = useState('');
  const [cat, setCat] = useState('all');
  const search = useDebounced(text);
  const cats = useLookups()?.expense_categories.filter((c) => c.is_active && c.scope !== 'business') ?? [];
  const q = useList<Expense>('/expenses' + qs({ search, ...(cat === 'unpaid' ? { unpaid: true } : cat === 'all' ? {} : { category_id: cat }) }));
  const add = () => router.push('/expense-form');
  return (
    <ListScreen tab title="Expenses" q={q} id={(x) => x.id} row={(x, last) => <ExpenseRow x={x} last={last} />}
      right={can('expenses.create') ? <IconButton icon="add" name="Add expense" onPress={add} /> : null}
      top={<>
        <Search value={text} onChange={setText} placeholder="Search expenses" />
        <Chips options={[['all', 'All'], ['unpaid', 'Not paid'], ...cats.map((c) => [c.id, c.name] as const)]} value={cat} onChange={setCat} />
        {q.total ? <T kind="small" tone="dim" num>{q.total} expenses, {inr(q.sum)}</T> : null}
      </>}
      empty={<Empty icon="receipt-outline" title="No expenses found" action={can('expenses.create') ? <Button title="Add expense" onPress={add} /> : undefined} />} />
  );
}
