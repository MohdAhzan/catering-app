import { router } from 'expo-router';
import { useState } from 'react';
import { qs, useList } from '@/lib/api';
import type { Customer } from '@/lib/types';
import { Button, Empty, Item, ListScreen } from '@/ui/base';
import { Search, useDebounced } from '@/ui/inputs';
import { useCan } from '@/ui/shared';

export default function Customers() {
  const can = useCan();
  const [text, setText] = useState('');
  const q = useList<Customer>('/customers' + qs({ search: useDebounced(text) }));
  return (
    <ListScreen title="Customers" q={q} id={(x) => x.id} top={<Search value={text} onChange={setText} placeholder="Name, phone or email" />}
      row={(x, last) => <Item title={x.name} sub={x.phone || x.email} last={last} onPress={() => router.push(`/customer/${x.id}`)} />}
      empty={<Empty icon="people-outline" title="No customers found" />}
      footer={can('customers.manage') ? <Button kind="action" icon="add" title="Add customer" onPress={() => router.push('/customer-form')} /> : undefined} />
  );
}
