import { useLocalSearchParams } from 'expo-router';
import { useEffect, useMemo } from 'react';
import { View } from 'react-native';
import { send, useGet, useLookups, useSave } from '@/lib/api';
import { isZero } from '@/lib/format';
import type { Recurring } from '@/lib/types';
import { Button, goBack, Screen, T } from '@/ui/base';
import { Chips, DateField, Field, NumberField, Toggle, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { gap } from '@/ui/theme';

const blank = { title: '', category_id: null as string | null, amount: '', frequency: 'monthly', start_date: null as string | null, is_active: true, notes: '' };

export default function RecurringForm() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const look = useLookups();
  const r = useGet<Recurring[]>(id ? '/recurring-expenses' : null).data?.find((x) => x.id === id);
  const loaded = useMemo(() => r && { title: r.title, category_id: r.category_id as string | null, amount: r.amount, frequency: r.frequency, start_date: r.start_date as string | null, is_active: r.is_active, notes: r.notes }, [r]);
  const { f, set, setF } = useForm(blank, loaded);
  useEffect(() => { if (!id && look?.today) setF((o) => ({ ...o, start_date: o.start_date ?? look.today })); }, [id, look?.today, setF]);
  const save = useSave(() => send(id ? 'PUT' : 'POST', id ? `/recurring-expenses/${id}` : '/recurring-expenses', f));
  const cats = look?.expense_categories.filter((c) => c.is_active && c.scope !== 'event') ?? [];
  return (
    <Screen title={id ? 'Repeating expense' : 'New repeating expense'} footer={<Button title="Save" busy={save.busy} disabled={!f.title.trim() || !f.category_id || isZero(f.amount) || !f.start_date} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Saved')} />}>
      <NumberField big label="Amount" value={f.amount} onChange={set('amount')} hint={id ? 'A new amount applies from the next due date.' : undefined} />
      <Field label="Name" value={f.title} onChange={set('title')} placeholder="e.g. Kitchen rent" />
      <View style={{ gap: gap.s }}><T kind="small" tone="dim">Category</T><Chips wrap options={cats.map((c) => [c.id, c.name] as const)} value={f.category_id} onChange={set('category_id')} /></View>
      <View style={{ gap: gap.s }}><T kind="small" tone="dim">Repeats</T><Chips options={[['weekly', 'Weekly'], ['monthly', 'Monthly'], ['yearly', 'Yearly']]} value={f.frequency} onChange={set('frequency')} /></View>
      {id ? <Toggle label="Active" hint="Turn off to stop adding new ones" value={f.is_active} onChange={set('is_active')} /> : <DateField label="First due date" value={f.start_date} onChange={set('start_date')} hint="A past date adds the ones already missed." />}
      <Field label="Notes" value={f.notes} onChange={set('notes')} lines={2} />
    </Screen>
  );
}
