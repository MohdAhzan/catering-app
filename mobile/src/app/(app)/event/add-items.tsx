import { useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, TextInput, View } from 'react-native';
import { qs, send, useList, useLookups, useSave } from '@/lib/api';
import { cleanDecimal, inr, isZero, perUnit } from '@/lib/format';
import type { CatalogItem } from '@/lib/types';
import { Button, Empty, goBack, Icon, ListScreen, Row, T } from '@/ui/base';
import { Chips, Search, useDebounced } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { gap, radius, useTheme } from '@/ui/theme';

/** Tick off dishes and set quantities on one page, then add them all together. */
export default function AddItems() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { c } = useTheme();
  const [text, setText] = useState('');
  const search = useDebounced(text);
  const [cat, setCat] = useState('all');
  const cats = useLookups()?.item_categories.filter((x) => x.is_active) ?? [];
  const q = useList<CatalogItem>('/items' + qs({ search, category_id: cat === 'all' ? '' : cat }));
  const [picked, setPicked] = useState<Record<string, string>>({});
  const chosen = Object.entries(picked).filter(([, v]) => !isZero(v));
  const save = useSave(() => send('POST', `/events/${id}/items`, { items: chosen.map(([catalog_item_id, quantity]) => ({ catalog_item_id, quantity })) }));
  const set = (k: string, v: string) => setPicked((p) => ({ ...p, [k]: v }));
  const step = (k: string, n: number) => set(k, String(Math.max(0, Number(picked[k] || 0) + n)));
  const square = { width: 44, height: 44, borderRadius: radius.s, backgroundColor: c.sunken, alignItems: 'center', justifyContent: 'center' } as const;
  return (
    <ListScreen title="Add items" q={q} id={(x) => x.id}
      top={<><Search value={text} onChange={setText} placeholder="Search the catalog" /><Chips options={[['all', 'All'], ...cats.map((x) => [x.id, x.name] as const)]} value={cat} onChange={setCat} /></>}
      empty={<Empty icon="restaurant-outline" title="No items found" body="An administrator can add items to the catalog." />}
      footer={<Button kind="action" title={chosen.length ? `Add ${chosen.length} ${chosen.length === 1 ? 'item' : 'items'}` : 'Set a quantity to add'} busy={save.busy} disabled={!chosen.length}
        onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Items added')} />}
      row={(x, last) => (
        <Row style={{ padding: gap.m, paddingLeft: gap.l, borderBottomWidth: last ? 0 : 1, borderColor: c.line, backgroundColor: isZero(picked[x.id]) ? undefined : c.brandSoft }}>
          <View style={{ flex: 1 }}><T style={{ fontWeight: '500' }}>{x.name}</T><T kind="small" tone="dim" num>{inr(x.selling_price)} {perUnit(x.unit?.name)}</T></View>
          <Pressable accessibilityRole="button" accessibilityLabel={`Less ${x.name}`} onPress={() => step(x.id, -1)} style={square}><Icon name="remove" size={20} /></Pressable>
          <TextInput accessibilityLabel={`Quantity of ${x.name}`} value={picked[x.id] ?? ''} onChangeText={(v) => set(x.id, cleanDecimal(v, 3))} placeholder="0" placeholderTextColor={c.dim} keyboardType="decimal-pad" selectTextOnFocus
            style={{ width: 58, height: 44, textAlign: 'center', color: c.text, fontSize: 17, fontWeight: '600', borderWidth: 1, borderColor: c.line, borderRadius: radius.s, backgroundColor: c.card }} />
          <Pressable accessibilityRole="button" accessibilityLabel={`More ${x.name}`} onPress={() => step(x.id, 1)} style={square}><Icon name="add" size={20} /></Pressable>
        </Row>
      )} />
  );
}
