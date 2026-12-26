import { router } from 'expo-router';
import { useState } from 'react';
import { qs, useList, useLookups } from '@/lib/api';
import { perUnit } from '@/lib/format';
import type { CatalogItem } from '@/lib/types';
import { Amount, Button, Empty, Item, ListScreen, T } from '@/ui/base';
import { Chips, Search, Toggle, useDebounced } from '@/ui/inputs';
import { useCan } from '@/ui/shared';
import { View } from 'react-native';

export default function Catalog() {
  const can = useCan();
  const [text, setText] = useState('');
  const [cat, setCat] = useState('all');
  const [old, setOld] = useState(false);
  const cats = useLookups()?.item_categories.filter((c) => c.is_active) ?? [];
  const q = useList<CatalogItem>('/items' + qs({ search: useDebounced(text), category_id: cat === 'all' ? '' : cat, inactive: old }));
  return (
    <ListScreen title="Item catalog" q={q} id={(x) => x.id}
      top={<><Search value={text} onChange={setText} placeholder="Search items" /><Chips options={[['all', 'All'], ...cats.map((c) => [c.id, c.name] as const)]} value={cat} onChange={setCat} />{can('items.update') ? <Toggle label="Show inactive items" value={old} onChange={setOld} /> : null}</>}
      empty={<Empty icon="restaurant-outline" title="No items found" body="Items you add here can be picked for any event." />}
      footer={can('items.create') ? <Button kind="action" icon="add" title="Add item" onPress={() => router.push('/item-form')} /> : undefined}
      row={(x, last) => <Item title={x.name} dim={!x.is_active} last={last} sub={[x.category?.name, x.is_active ? null : 'Inactive'].filter(Boolean).join(' · ')} onPress={can('items.update') ? () => router.push(`/item-form?id=${x.id}&name=${encodeURIComponent(x.name)}`) : undefined}
        right={<View style={{ alignItems: 'flex-end' }}><Amount v={x.selling_price} /><T kind="small" tone="dim">{perUnit(x.unit?.name)}</T></View>} />} />
  );
}
