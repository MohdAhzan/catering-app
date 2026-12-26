import { useLocalSearchParams } from 'expo-router';
import { useMemo } from 'react';
import { View } from 'react-native';
import { send, useGet, useSave, useSession } from '@/lib/api';
import type { Permission, Role, User } from '@/lib/types';
import { Button, Card, goBack, Icon, Item, Load, Screen, T } from '@/ui/base';
import { Field, Toggle, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { useCan } from '@/ui/shared';
import { gap, useTheme } from '@/ui/theme';

export default function UserForm() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const { c } = useTheme();
  const can = useCan();
  const me = useSession((s) => s.user);
  const users = useGet<User[]>(id ? '/users' : null);
  const u = users.data?.find((x) => x.id === id);
  const roles = useGet<{ roles: Role[]; permissions: Permission[] }>('/roles').data?.roles ?? [];
  const loaded = useMemo(() => u && { name: u.name, email: u.email, phone: u.phone, role_id: u.role_id as string | null, password: '', is_active: u.is_active }, [u]);
  const { f, set } = useForm({ name: '', email: '', phone: '', role_id: null as string | null, password: '', is_active: true }, loaded);
  const save = useSave(() => send(id ? 'PUT' : 'POST', id ? `/users/${id}` : '/users', f));
  const self = id === me?.id;
  // The server refuses roles stronger than your own; don't offer them either.
  const offered = roles.filter((r) => r.id === f.role_id || (me?.role_key === 'partner' ? true : !r.is_owner && r.permissions.every((p) => can(p) || p.endsWith('_assigned'))));
  const form = (
    <>
      <Field label="Name" value={f.name} onChange={set('name')} autoFocus={!id} />
      <Field label="Email" value={f.email} onChange={set('email')} keyboard="email-address" hint="They sign in with this" />
      <Field label="Phone" value={f.phone} onChange={set('phone')} keyboard="phone-pad" />
      <Field label={id ? 'New password (leave empty to keep)' : 'Password'} value={f.password} onChange={set('password')} secure complete="new-password" hint={id ? 'Setting one signs them out everywhere.' : 'At least 8 characters. They can change it from their profile.'} />
      <View style={{ gap: gap.s }}>
        <T kind="small" tone="dim">Role{self ? ' (you can’t change your own)' : ''}</T>
        <Card flush>{offered.map((r, i) => <Item key={r.id} title={r.name} sub={r.description} last={i === offered.length - 1} right={r.id === f.role_id ? <Icon name="checkmark-circle" color={c.brand} /> : <View />} onPress={self ? undefined : () => set('role_id')(r.id)} />)}</Card>
      </View>
      {id && !self ? <Toggle label="Can sign in" hint="Turning this off signs them out straight away. Their past records stay." value={f.is_active} onChange={set('is_active')} disabled={!can('users.delete')} /> : null}
    </>
  );
  return (
    <Screen title={id ? 'Team member' : 'New team member'} footer={<Button title="Save" busy={save.busy} disabled={!f.name.trim() || !f.email.trim() || !f.role_id || (!id && f.password.length < 8)} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Team member saved')} />}>
      {id ? <Load q={users}>{form}</Load> : form}
    </Screen>
  );
}
