import { useState } from 'react';
import { View } from 'react-native';
import { send, useGet, useSave } from '@/lib/api';
import type { ExpenseCategory, Lookups } from '@/lib/types';
import { Button, Card, Item, Load, Screen, T } from '@/ui/base';
import { Chips, Field, Segments, Toggle } from '@/ui/inputs';
import { attempt, Sheet } from '@/ui/overlays';
import { useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

const kinds = { expense: 'expense-categories', items: 'item-categories', units: 'units' } as const;
type Kind = keyof typeof kinds;
const groups = [['groceries', 'Groceries'], ['labour', 'Labour'], ['transport', 'Transport'], ['equipment', 'Equipment'], ['overhead', 'Overheads'], ['miscellaneous', 'Miscellaneous'], ['other', 'Other']] as const;
const scopes = [['event', 'Events'], ['business', 'Business'], ['both', 'Both']] as const;
interface Entry { id?: string; name: string; is_active: boolean; scope: string; report_group: string }

export default function Lists() {
  const can = useCan();
  const tabs = ([['expense', 'Expense types', can('business_expenses.manage')], ['items', 'Item types', can('items.update')], ['units', 'Units', can('items.update')]] as const).filter((t) => t[2]).map(([k, n]) => [k, n] as const);
  const [kind, setKind] = useState<Kind>(tabs[0]?.[0] ?? 'expense');
  const q = useGet<Lookups>('/lookups');
  const rows = (kind === 'expense' ? q.data?.expense_categories : kind === 'items' ? q.data?.item_categories : q.data?.units) ?? [];
  const [at, setAt] = useState<Entry | null>(null);
  const save = useSave((e: Entry) => send(e.id ? 'PUT' : 'POST', `/lookups/${kinds[kind]}${e.id ? `/${e.id}` : ''}`, e));
  const patch = (p: Partial<Entry>) => setAt((o) => o && { ...o, ...p });
  return (
    <Screen title="Categories and units" footer={<Button kind="action" icon="add" title="Add" onPress={() => setAt({ name: '', is_active: true, scope: 'event', report_group: 'other' })} />}>
      <Segments options={tabs} value={kind} onChange={setKind} />
      <Load q={q}>
        <Card flush>{rows.map((r, i) => {
          const x = r as Partial<ExpenseCategory>;
          return <Item key={r.id} title={r.name} dim={!r.is_active} last={i === rows.length - 1} sub={[kind === 'expense' && (x.report_group === 'gst' ? 'Business · not counted against profit' : `${scopes.find(([k]) => k === x.scope)?.[1]} · reported as ${groups.find(([k]) => k === x.report_group)?.[1].toLowerCase()}`), !r.is_active && 'Hidden'].filter(Boolean).join(' · ')}
            onPress={() => setAt({ id: r.id, name: r.name, is_active: r.is_active, scope: x.scope ?? 'both', report_group: x.report_group ?? 'other' })} />;
        })}</Card>
      </Load>
      <Sheet open={!!at} onClose={() => setAt(null)} title={at?.id ? 'Edit' : 'Add'} footer={<Button title="Save" busy={save.busy} disabled={!at?.name.trim()} onPress={() => void attempt(async () => { await save.run(at!); setAt(null); }, 'Saved')} />}>
        {at ? <>
          <Field label="Name" value={at.name} onChange={(name) => patch({ name })} autoFocus={!at.id} />
          {kind === 'expense' && at.report_group === 'gst' ? <T kind="small" tone="dim">GST was never counted as income, so paying it does not reduce profit. It shows in the cash view.</T> : kind === 'expense' ? <>
            <View style={{ gap: gap.s }}><T kind="small" tone="dim">Used for</T><Chips options={scopes} value={at.scope as never} onChange={(scope) => patch({ scope })} /></View>
            <View style={{ gap: gap.s }}><T kind="small" tone="dim">Group in reports</T><Chips wrap options={groups} value={at.report_group as never} onChange={(report_group) => patch({ report_group })} /></View>
          </> : null}
          {at.id ? <Toggle label="Show when choosing" hint="Hiding it doesn't change past records" value={at.is_active} onChange={(is_active) => patch({ is_active })} /> : null}
        </> : null}
      </Sheet>
    </Screen>
  );
}
