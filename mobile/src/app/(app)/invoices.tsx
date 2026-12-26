import { router } from 'expo-router';
import { useState } from 'react';
import { qs, useList } from '@/lib/api';
import type { Invoice } from '@/lib/types';
import { Amount, Badge, Empty, Item, ListScreen } from '@/ui/base';
import { Chips, Search, useDebounced } from '@/ui/inputs';
import { View } from 'react-native';

export default function Invoices() {
  const [text, setText] = useState('');
  const [status, setStatus] = useState('all');
  const q = useList<Invoice>('/invoices' + qs({ search: useDebounced(text), status: status === 'all' ? '' : status }));
  return (
    <ListScreen title="Invoices" q={q} id={(x) => x.id}
      top={<><Search value={text} onChange={setText} placeholder="Number, event or customer" /><Chips options={[['all', 'All'], ['draft', 'Drafts'], ['issued', 'Issued'], ['cancelled', 'Cancelled']]} value={status} onChange={setStatus} /></>}
      empty={<Empty icon="document-text-outline" title="No invoices found" body="Open an event and choose Create invoice." />}
      row={(x, last) => <Item title={x.number} sub={`${x.event_name} · ${x.customer_name}`} last={last} onPress={() => router.push(`/invoice/${x.id}`)} right={<View style={{ alignItems: 'flex-end', gap: 3 }}><Amount v={x.total} /><Badge v={x.status} /></View>} />} />
  );
}
