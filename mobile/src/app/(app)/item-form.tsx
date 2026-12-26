import { useLocalSearchParams } from 'expo-router';
import { useMemo } from 'react';
import { View } from 'react-native';
import { qs, send, useGet, useLookups, useSave } from '@/lib/api';
import type { CatalogItem, List } from '@/lib/types';
import { Button, goBack, Load, Row, Screen, T } from '@/ui/base';
import { Chips, Field, NumberField, Toggle, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

const blank = { name: '', category_id: null as string | null, unit_id: null as string | null, description: '', selling_price: '', cost_price: '', is_active: true };

export default function ItemForm() {
  const { id, name } = useLocalSearchParams<{ id?: string; name?: string }>();
  const can = useCan();
  const look = useLookups();
  const q = useGet<List<CatalogItem>>(id ? '/items' + qs({ search: name, inactive: true, limit: 200 }) : null);
  const x = q.data?.data.find((i) => i.id === id);
  const loaded = useMemo(() => x && { name: x.name, category_id: x.category_id as string | null, unit_id: x.unit_id as string | null, description: x.description, selling_price: x.selling_price, cost_price: x.cost_price ?? '', is_active: x.is_active }, [x]);
  const { f, set } = useForm(blank, loaded);
  const save = useSave(() => send(id ? 'PUT' : 'POST', id ? `/items/${id}` : '/items', { ...f, cost_price: f.cost_price || null }));
  const form = (
    <>
      <Field label="Name" value={f.name} onChange={set('name')} autoFocus={!id} />
      <View style={{ gap: gap.s }}><T kind="small" tone="dim">Category</T><Chips wrap options={(look?.item_categories ?? []).filter((c) => c.is_active || c.id === f.category_id).map((c) => [c.id, c.name] as const)} value={f.category_id} onChange={set('category_id')} /></View>
      <View style={{ gap: gap.s }}><T kind="small" tone="dim">Priced per</T><Chips wrap options={(look?.units ?? []).filter((c) => c.is_active || c.id === f.unit_id).map((c) => [c.id, c.name] as const)} value={f.unit_id} onChange={set('unit_id')} /></View>
      <Row style={{ gap: gap.m, alignItems: 'flex-start' }}>
        <View style={{ flex: 1 }}><NumberField label="Selling price" value={f.selling_price} onChange={set('selling_price')} /></View>
        <View style={{ flex: 1 }}><NumberField label="Cost price (optional)" value={f.cost_price} onChange={set('cost_price')} /></View>
      </Row>
      {id ? <T kind="small" tone="dim">A new price applies to items added from now on. Events that already have this item keep their price.</T> : null}
      <Field label="Description" value={f.description} onChange={set('description')} lines={2} />
      {id ? <Toggle label="Active" hint="Inactive items can't be added to events" value={f.is_active} onChange={set('is_active')} disabled={!can('items.delete')} /> : null}
    </>
  );
  return (
    <Screen title={id ? 'Edit item' : 'New item'} footer={<Button title="Save item" busy={save.busy} disabled={!f.name.trim() || !f.category_id || !f.unit_id || !f.selling_price} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Item saved')} />}>
      {id ? <Load q={q}>{form}</Load> : form}
    </Screen>
  );
}
