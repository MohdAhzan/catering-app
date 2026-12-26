import { useState } from 'react';
import { qs, useGet, useList } from '@/lib/api';
import { when } from '@/lib/format';
import type { Audit, User } from '@/lib/types';
import { AuditSheet } from '@/ui/audit';
import { Empty, Item, ListScreen } from '@/ui/base';
import { Chips, Search, Select, useDebounced } from '@/ui/inputs';
import { useCan } from '@/ui/shared';

const types = [['all', 'Everything'], ['event', 'Events'], ['event_item', 'Items'], ['expense', 'Expenses'], ['payment', 'Payments'], ['invoice', 'Invoices'], ['catalog_item', 'Catalog'], ['customer', 'Customers'], ['user', 'Team'], ['role', 'Permissions'], ['settings', 'Settings']] as const;

export default function Activity() {
  const can = useCan();
  const [text, setText] = useState('');
  const [type, setType] = useState<(typeof types)[number][0]>('all');
  const [user, setUser] = useState<string | null>(null);
  const [at, setAt] = useState<Audit | null>(null);
  const people = useGet<User[]>(can('users.view') && '/users').data ?? [];
  const q = useList<Audit>('/audit-logs' + qs({ search: useDebounced(text), entity_type: type === 'all' ? '' : type, user_id: user }));
  return (
    <>
      <ListScreen title="Activity log" q={q} id={(a) => String(a.id)}
        top={<><Search value={text} onChange={setText} placeholder="Search activity" /><Chips options={types} value={type} onChange={setType} />{people.length ? <Select label="Person" value={user} onChange={setUser} optional="Anyone" placeholder="Anyone" options={people} /> : null}</>}
        row={(a, last) => <Item title={a.summary} sub={`${a.user_name} · ${when(a.created_at)}`} last={last} onPress={() => setAt(a)} />}
        empty={<Empty icon="time-outline" title="No activity found" />} />
      <AuditSheet entry={at} onClose={() => setAt(null)} />
    </>
  );
}
