import { router } from 'expo-router';
import { View } from 'react-native';
import { allowAlerts, useAlerts } from '@/lib/alerts';
import { send, useGet, useLookups, useSave } from '@/lib/api';
import { clock, relativeDay } from '@/lib/format';
import type { Alert, Reminder, Reminders, ReminderSettings } from '@/lib/types';
import { Button, Card, Empty, Icon, IconButton, Item, Load, Row, Screen, Section, T, type IconName } from '@/ui/base';
import { Chips, Toggle } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { useCan } from '@/ui/shared';
import { gap, useTheme } from '@/ui/theme';

const icons: Record<Alert['kind'], IconName> = { mine: 'alarm-outline', event: 'calendar-outline', payment: 'cash-outline', completion: 'checkmark-done-outline', bill: 'receipt-outline' };
const TIMES = ['07:00', '08:00', '09:00', '18:00', '20:00'];

/** The server sends times with the business's own offset, so the text is already right. */
const local = (iso: string) => ({ date: iso.slice(0, 10), time: iso.slice(11, 16) });

export default function RemindersPage() {
  const can = useCan();
  const { c } = useTheme();
  const today = useLookups()?.today ?? '';
  const q = useGet<Reminders>('/reminders');
  const d = q.data;
  const change = useSave((s: ReminderSettings) => send('PUT', '/reminders/settings', s));
  const done = useSave((r: Reminder) => send('PUT', `/reminders/${r.id}`, { title: r.title, note: r.note, date: r.date, time: r.time, event_id: r.event_id, done: !r.done_at }));
  const set = (p: Partial<ReminderSettings>) => d && void attempt(() => change.run({ ...d.settings, ...p }));
  const s = d?.settings;
  const auto = d?.schedule.filter((a) => a.kind !== 'mine') ?? [];
  return (
    <Screen title="Reminders" footer={<Button kind="action" icon="add" title="New reminder" onPress={() => router.push('/reminder-form')} />}>
      <AllowAlerts />
      <Load q={q}>
        {d && s ? <>
          <Section title="My reminders">
            <Card flush>{d.mine.length ? d.mine.map((r, i) => (
              // The tick sits beside the row, not in it, so screen readers can reach both.
              <Row key={r.id} style={{ gap: 0, paddingRight: gap.s, borderBottomWidth: i === d.mine.length - 1 ? 0 : 1, borderColor: c.line }}><View style={{ flex: 1 }}><Item title={r.title} dim={!!r.done_at} last right={null} onPress={() => router.push(`/reminder-form?id=${r.id}`)}
                sub={<T kind="small" tone={!r.done_at && new Date(r.remind_at) < new Date() ? 'warn' : 'dim'}>{[today && relativeDay(r.date, today), clock(r.time), r.event_name].filter(Boolean).join(' · ')}</T>}
              /></View><IconButton icon={r.done_at ? 'checkmark-circle' : 'ellipse-outline'} name={r.done_at ? `Mark ${r.title} not done` : `Mark ${r.title} done`} onPress={() => void attempt(() => done.run(r))} /></Row>
            )) : <Empty icon="alarm-outline" title="Nothing to remember yet" body="Add one for anything: order gas, confirm staff, call a customer." />}</Card>
          </Section>
          <Section title="Coming automatically">
            <Card flush>{auto.length ? auto.slice(0, 8).map((a, i) => {
              const t = local(a.at);
              return <Item key={a.key} icon={icons[a.kind]} title={a.title.replace(/^(Today|Tomorrow|In a week): /, '')} sub={`${today && relativeDay(t.date, today)} · ${clock(t.time)}${a.title.startsWith('Tomorrow: ') ? ' · the day before' : a.title.startsWith('In a week: ') ? ' · a week before' : ''}`} last={i === Math.min(auto.length, 8) - 1} onPress={a.event_id ? () => router.push(`/event/${a.event_id}`) : undefined} />;
            }) : <Empty icon="notifications-off-outline" title="Nothing in the next 30 days" />}</Card>
          </Section>
          <Section title="Remind me about">
            <Card>
              <Toggle label="Events, on the day" value={s.same_day} onChange={(v) => set({ same_day: v })} />
              <Toggle label="Events, the day before" value={s.day_before} onChange={(v) => set({ day_before: v })} />
              <Toggle label="Events, a week before" value={s.week_before} onChange={(v) => set({ week_before: v })} />
              {can('events.view_financials') ? <Toggle label="Payments to collect" hint="3, 7, 14, 30 and 60 days after an event with a balance" value={s.payments} onChange={(v) => set({ payments: v })} /> : null}
              {can('events.update') ? <Toggle label="Events to mark completed" hint="The day after, so profit is up to date" value={s.completion} onChange={(v) => set({ completion: v })} /> : null}
              {can('business_expenses.view') ? <Toggle label="Repeating bills" hint="Rent, internet and others on their due date" value={s.bills} onChange={(v) => set({ bills: v })} /> : null}
              <View style={{ gap: gap.s }}><T kind="small" tone="dim">At what time</T><Chips wrap options={[...new Set([...TIMES, s.at_time])].sort().map((t) => [t, clock(t)] as const)} value={s.at_time} onChange={(at_time) => set({ at_time })} /></View>
            </Card>
            <T kind="small" tone="dim">These settings are yours only. Reminders on this phone are brought up to date whenever you open the app.</T>
          </Section>
        </> : null}
      </Load>
    </Screen>
  );
}

/** Shown until this phone may show notifications. */
export function AllowAlerts() {
  const { c } = useTheme();
  const status = useAlerts((s) => s.status);
  if (status !== 'off' && status !== 'blocked') return null;
  return (
    <Card style={{ backgroundColor: c.brandSoft, borderColor: c.brandSoft }}>
      <Row><Icon name="notifications-outline" color={c.brand} /><T style={{ flex: 1 }}>{status === 'off' ? 'Let this phone remind you, even when the app is closed.' : 'Notifications are turned off for this app in your phone settings.'}</T></Row>
      <Button title={status === 'off' ? 'Turn on notifications' : 'Open phone settings'} onPress={() => void attempt(allowAlerts)} />
    </Card>
  );
}
