import { router } from 'expo-router';
import { useGet } from '@/lib/api';
import type { Permission, Role } from '@/lib/types';
import { Button, Card, Item, Load, Screen, T } from '@/ui/base';
import { useCan } from '@/ui/shared';

export default function Roles() {
  const can = useCan();
  const q = useGet<{ roles: Role[]; permissions: Permission[] }>('/roles');
  const rows = q.data?.roles ?? [];
  return (
    <Screen title="Roles and permissions" footer={can('roles.manage') ? <Button kind="action" icon="add" title="New role" onPress={() => router.push('/role/new')} /> : undefined}>
      <T tone="dim">A role decides what everyone who has it can see and do. Changes apply immediately.</T>
      <Load q={q}><Card flush>{rows.map((r, i) => <Item key={r.id} icon="key-outline" title={r.name} last={i === rows.length - 1} sub={`${r.description ? r.description + ' · ' : ''}${r.is_owner ? 'everything' : `${r.permissions.length} permissions`}`} onPress={() => router.push(`/role/${r.id}`)} />)}</Card></Load>
    </Screen>
  );
}
