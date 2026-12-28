import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { logout, send, useSession } from '@/lib/api';
import { Button, Card, Line, Row, Screen, Section, T } from '@/ui/base';
import { Field, Segments } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { CHART_THEMES, gap, setChartLook, setMode, useChartColors, useChartLook, useMode, useTheme, type ChartTheme } from '@/ui/theme';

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
      <Section title="Chart colours"><Row style={{ gap: gap.m }}>{CHART_THEMES.map(([k, name]) => <Swatch key={k} theme={k} name={name} />)}</Row></Section>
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

function Swatch({ theme, name }: { theme: ChartTheme; name: string }) {
  const { c } = useTheme();
  const on = useChartLook((s) => s.theme === theme);
  return (
    <Pressable accessibilityRole="radio" accessibilityState={{ checked: on }} accessibilityLabel={`${name} chart colours`} onPress={() => setChartLook({ theme })}
      style={{ flex: 1, alignItems: 'center', gap: gap.s, padding: gap.m, borderRadius: 14, borderWidth: 2, borderColor: on ? c.brand : c.line, backgroundColor: c.card }}>
      <Row style={{ alignItems: 'flex-end', gap: 3, height: 34 }}>{useChartColors(theme).map((x, i) => <View key={x} style={{ width: 8, height: [22, 32, 16, 26, 12][i], borderRadius: 2, backgroundColor: x }} />)}</Row>
      <T kind="small" style={{ fontWeight: on ? '700' : '400' }}>{name}</T>
    </Pressable>
  );
}
