import { router } from 'expo-router';
import { menu, useAllowed } from '@/features';
import { logout, useSession } from '@/lib/api';
import { Card, Item, Screen, Section } from '@/ui/base';
import { ask } from '@/ui/overlays';

export default function More() {
  const allowed = useAllowed();
  const user = useSession((s) => s.user);
  const out = async () => { if ((await ask({ title: 'Sign out?', confirm: 'Sign out' })) !== null) await logout(); };
  return (
    <Screen tab title="More">
      {menu.map((g) => {
        const items = allowed(g.items);
        return items.length ? (
          <Section key={g.title} title={g.title}>
            <Card flush>{items.map((f, i) => <Item key={f.href} icon={f.icon} title={f.title} sub={f.sub} last={i === items.length - 1} onPress={() => router.push(f.href as never)} />)}</Card>
          </Section>
        ) : null;
      })}
      <Card flush><Item icon="log-out-outline" title="Sign out" sub={`${user?.name} · ${user?.role}`} tone="bad" last onPress={() => void out()} /></Card>
    </Screen>
  );
}
