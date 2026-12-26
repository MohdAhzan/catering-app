import { useLocalSearchParams } from 'expo-router';
import { useMemo } from 'react';
import { send, useGet, useSave, useSession } from '@/lib/api';
import type { Permission, Role } from '@/lib/types';
import { Button, Card, goBack, Load, Screen, Section, T } from '@/ui/base';
import { Field, Toggle, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { useCan } from '@/ui/shared';

export default function RolePage() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const isNew = id === 'new';
  const can = useCan();
  const me = useSession((s) => s.user);
  const q = useGet<{ roles: Role[]; permissions: Permission[] }>('/roles');
  const r = q.data?.roles.find((x) => x.id === id);
  const loaded = useMemo(() => r && { name: r.name, description: r.description, permissions: r.permissions }, [r]);
  const { f, set } = useForm({ name: '', description: '', permissions: [] as string[] }, loaded);
  const save = useSave(() => send(isNew ? 'POST' : 'PUT', isNew ? '/roles' : `/roles/${id}`, f));
  const locked = !can('roles.manage') || !!r?.is_owner || (!!r && r.key === me?.role_key);
  const groups = [...new Set(q.data?.permissions.map((p) => p.group))];
  const flip = (k: string, on: boolean) => set('permissions')(on ? [...f.permissions, k] : f.permissions.filter((x) => x !== k));
  return (
    <Screen title={isNew ? 'New role' : r?.name ?? 'Role'} footer={locked ? undefined : <Button title="Save role" busy={save.busy} disabled={!f.name.trim()} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Role saved')} />}>
      <Load q={q}>
        {r?.is_owner ? <T tone="dim">Partners always have every permission, including ones added later.</T> : locked ? <T tone="dim">You can look at this role but not change it.</T> : <><Field label="Name" value={f.name} onChange={set('name')} /><Field label="Description" value={f.description} onChange={set('description')} /></>}
        {groups.map((g) => (
          <Section key={g} title={g}>
            <Card>{q.data!.permissions.filter((p) => p.group === g).map((p) => <Toggle key={p.key} label={p.description} value={f.permissions.includes(p.key)} onChange={(v) => flip(p.key, v)} disabled={locked || !can(p.key)} />)}</Card>
          </Section>
        ))}
      </Load>
    </Screen>
  );
}
