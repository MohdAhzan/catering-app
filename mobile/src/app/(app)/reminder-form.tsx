import { useLocalSearchParams } from 'expo-router';
import { useMemo } from 'react';
import { View } from 'react-native';
import { allowAlerts, useAlerts } from '@/lib/alerts';
import { send, useGet, useLookups, useSave } from '@/lib/api';
import { addDays, clock, day, parseTime } from '@/lib/format';
import type { EventView, List, Reminders } from '@/lib/types';
import { Button, goBack, Load, Screen, T } from '@/ui/base';
import { Chips, DateField, Field, Select, useForm } from '@/ui/inputs';
import { ask, attempt } from '@/ui/overlays';
import { gap } from '@/ui/theme';

const IDEAS = ['Call the customer', 'Collect the advance', 'Confirm staff', 'Buy groceries', 'Order gas', 'Book a vehicle'];

export default function ReminderForm() {
  const { id, eventId } = useLocalSearchParams<{ id?: string; eventId?: string }>();
  const today = useLookups()?.today;
  const q = useGet<Reminders>(id ? '/reminders' : null);
  const r = q.data?.mine.find((x) => x.id === id);
  const loaded = useMemo(() => r && { title: r.title, note: r.note, date: r.date as string | null, time: clock(r.time), event_id: r.event_id }, [r]);
  const { f, set } = useForm({ title: '', note: '', date: null as string | null, time: '9 am', event_id: eventId ?? (null as string | null) }, loaded);
  const events = useGet<List<EventView>>('/events?when=upcoming&sort=date&limit=100').data?.data ?? [];
  const linked = useGet<EventView>(f.event_id && !events.some((e) => e.id === f.event_id) ? `/events/${f.event_id}` : null).data;
  const time = parseTime(f.time);
  const save = useSave(() => send(id ? 'PUT' : 'POST', id ? `/reminders/${id}` : '/reminders', { ...f, time }));
  const remove = useSave(() => send('DELETE', `/reminders/${id}`));
  const submit = () => void attempt(async () => {
    await save.run();
    goBack();
    if (useAlerts.getState().status === 'off') await allowAlerts(); // the moment it makes sense to ask
  }, 'Reminder saved');
  const form = (
    <>
      <Field label="Remind me to" value={f.title} onChange={set('title')} autoFocus={!id && !eventId} />
      {!id && !f.title ? <Chips options={IDEAS.map((t) => [t, t] as const)} value={null} onChange={set('title')} /> : null}
      <DateField label="Date" value={f.date} onChange={set('date')} min={today} />
      {today ? <Chips options={[[today, 'Today'], [addDays(today, 1), 'Tomorrow'], [addDays(today, 7), 'In a week']]} value={f.date} onChange={set('date')} /> : null}
      <View style={{ gap: gap.s }}>
        <Field label="Time" value={f.time} onChange={set('time')} placeholder="9:30 am" hint={time ? clock(time) : 'For example 9:30 am or 18:00'} />
        <Chips options={['08:00', '12:00', '16:00', '19:00'].map((t) => [t, clock(t)] as const)} value={time} onChange={(t) => set('time')(clock(t))} />
      </View>
      <Select label="For an event" value={f.event_id} shown={linked?.name} onChange={set('event_id')} optional="No event" placeholder="No event" options={events.map((e) => ({ id: e.id, name: e.name, sub: day(e.event_date) }))} />
      <Field label="Note" value={f.note} onChange={set('note')} lines={2} />
      <T kind="small" tone="dim">Only you will see this reminder.</T>
      {id ? <Button kind="danger" title="Delete reminder" onPress={() => void (async () => { if ((await ask({ title: 'Delete this reminder?', confirm: 'Delete', danger: true })) !== null && (await attempt(() => remove.run(), 'Reminder deleted'))) goBack(); })()} /> : null}
    </>
  );
  return (
    <Screen title={id ? 'Edit reminder' : 'New reminder'} footer={<Button title="Save reminder" busy={save.busy} disabled={!f.title.trim() || !f.date || !time || (!!id && !r)} onPress={submit} />}>
      {id ? <Load q={q}>{form}</Load> : form}
    </Screen>
  );
}
