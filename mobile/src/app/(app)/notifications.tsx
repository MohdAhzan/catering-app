import { router } from 'expo-router';
import { View } from 'react-native';
import { send, useGet, useSave } from '@/lib/api';
import { when } from '@/lib/format';
import type { Notice } from '@/lib/types';
import { Card, Empty, Item, LinkText, Load, Screen, T } from '@/ui/base';
import { attempt } from '@/ui/overlays';
import { AllowAlerts } from './reminders';
import { useTheme } from '@/ui/theme';

export default function Notifications() {
  const { c } = useTheme();
  const q = useGet<{ data: Notice[]; unread: number }>('/notifications?limit=50');
  const read = useSave((id?: string) => send('POST', `/notifications/${id ? id + '/' : ''}read`));
  const rows = q.data?.data ?? [];
  return (
    <Screen title="Notifications" right={q.data?.unread ? <LinkText onPress={() => void attempt(() => read.run())}>Mark all read</LinkText> : null}>
      <AllowAlerts />
      <Item icon="alarm-outline" title="Reminders" sub="Choose what you are reminded of, or add your own" last onPress={() => router.push('/reminders')} />
      <Load q={q}><Card flush>{rows.length ? rows.map((n, i) => (
        <Item key={n.id} title={n.title} last={i === rows.length - 1} sub={<View><T kind="small" tone="dim">{n.body}</T><T kind="small" tone="dim">{when(n.created_at)}</T></View>}
          right={n.read_at ? <View /> : <View accessibilityLabel="Unread" style={{ width: 10, height: 10, borderRadius: 5, backgroundColor: c.action }} />}
          onPress={() => { if (!n.read_at) void read.run(n.id).catch(() => {}); if (n.event_id) router.push(`/event/${n.event_id}`); else if (n.type.startsWith('backup_')) router.push('/backup'); else if (n.type === 'reminder') router.push('/reminders'); }} />
      )) : <Empty icon="notifications-outline" title="You're all caught up" body="Assignments, payments and changes to your events appear here." />}</Card></Load>
    </Screen>
  );
}
