import { router } from 'expo-router';
import { useGet } from '@/lib/api';
import type { User } from '@/lib/types';
import { Button, Card, Item, Load, Screen } from '@/ui/base';
import { useCan } from '@/ui/shared';

export default function Team() {
  const can = useCan();
  const q = useGet<User[]>('/users');
  const rows = q.data ?? [];
  return (
    <Screen title="Team members" footer={can('users.create') ? <Button kind="action" icon="person-add-outline" title="Add team member" onPress={() => router.push('/user-form')} /> : undefined}>
      <Load q={q}><Card flush>{rows.map((u, i) => <Item key={u.id} icon="person-circle-outline" title={u.name} dim={!u.is_active} last={i === rows.length - 1} sub={`${u.role?.name} · ${u.is_active ? u.email : 'Deactivated'}`} onPress={can('users.update') ? () => router.push(`/user-form?id=${u.id}`) : undefined} />)}</Card></Load>
    </Screen>
  );
}
