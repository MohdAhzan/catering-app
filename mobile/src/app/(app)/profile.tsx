import { useState } from 'react';
import { logout, send, useSession } from '@/lib/api';
import { Button, Card, Line, Screen, Section, T } from '@/ui/base';
import { Field, Segments } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { setMode, useMode } from '@/ui/theme';

export default function Profile() {
  const user = useSession((s) => s.user);
  const mode = useMode((s) => s.mode);
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [busy, setBusy] = useState(false);
  const change = async () => {
    setBusy(true);
    if (await attempt(() => send('POST', '/me/password', { current, new: next }), 'Password changed. Please sign in again.')) await logout();
    setBusy(false);
  };
  return (
    <Screen title="My profile">
      <Card><Line k="Name">{user?.name ?? ''}</Line><Line k="Email">{user?.email ?? ''}</Line><Line k="Role">{user?.role ?? ''}</Line></Card>
      <Section title="Appearance"><Segments options={[['system', 'Same as phone'], ['light', 'Light'], ['dark', 'Dark']]} value={mode} onChange={setMode} /></Section>
      <Section title="Change password">
        <Card>
          <Field label="Current password" value={current} onChange={setCurrent} secure complete="current-password" />
          <Field label="New password" value={next} onChange={setNext} secure complete="new-password" hint="At least 8 characters" />
          <Button title="Change password" busy={busy} disabled={!current || next.length < 8} onPress={() => void change()} />
          <T kind="small" tone="dim">You’ll be signed out on every device.</T>
        </Card>
      </Section>
    </Screen>
  );
}
