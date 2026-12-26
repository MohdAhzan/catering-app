import { router, useLocalSearchParams } from 'expo-router';
import { useEffect, useMemo, useState } from 'react';
import { View } from 'react-native';
import { qs, send, useGet, useLookups, useSave } from '@/lib/api';
import type { Customer, EventView, List, Named } from '@/lib/types';
import { Button, Card, goBack, Load, Row, Screen, Section, T } from '@/ui/base';
import { Chips, DateField, Field, NumberField, Segments, Select, useDebounced, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

const TYPES = ['Wedding', 'Engagement', 'Birthday', 'Corporate', 'House warming', 'Religious', 'Other'];
const blank = { name: '', customer_id: null as string | null, event_date: null as string | null, event_time: '', location: '', event_type: '', guests: '', description: '', notes: '', admin_id: null as string | null,
  pricing: 'items' as 'items' | 'agreed', agreed_amount: '', discount: '', additional_charges: '', status: 'confirmed' as string, manager_id: null as string | null, version: 0 };

export default function EventForm() {
  const { id, customerId } = useLocalSearchParams<{ id?: string; customerId?: string }>();
  const can = useCan();
  const q = useGet<EventView>(id ? `/events/${id}` : null);
  const e = q.data;
  const loaded = useMemo(() => e && {
    ...blank, name: e.name, customer_id: e.customer_id, event_date: e.event_date, event_time: e.event_time, location: e.location, event_type: e.event_type, guests: e.guests ? String(e.guests) : '',
    description: e.description, notes: e.notes, admin_id: e.admin?.id ?? null, pricing: e.agreed_amount != null ? ('agreed' as const) : ('items' as const), agreed_amount: e.agreed_amount ?? '',
    discount: e.financials?.discount ?? '', additional_charges: e.financials?.additional_charges ?? '', version: e.version,
  }, [e]);
  const { f, set, setF } = useForm({ ...blank, customer_id: customerId ?? null }, loaded);
  // A customer added from this form comes back as a parameter; keep what was typed.
  useEffect(() => { if (customerId) setF((o) => ({ ...o, customer_id: customerId })); }, [customerId, setF]);
  const [find, setFind] = useState('');
  const search = useDebounced(find);
  const customers = useGet<List<Customer>>(can('customers.view') && '/customers' + qs({ search, limit: 30 })).data?.data ?? [];
  const picked = useGet<Customer>(!id && f.customer_id && can('customers.view') && `/customers/${f.customer_id}`).data;
  const people = useGet<(Named & { role: string; open_events: number })[]>(can('events.assign') && '/users/assignable').data ?? [];
  const today = useLookups()?.today;
  const full = !id || can('events.update');
  const money = can('events.view_financials');
  const save = useSave(() => {
    const { pricing, version, manager_id, status, ...rest } = f;
    return send<EventView>(id ? 'PUT' : 'POST', id ? `/events/${id}` : '/events', {
      ...rest, customer_id: f.customer_id ?? undefined, guests: Number(f.guests || 0), discount: f.discount || '0', additional_charges: f.additional_charges || '0',
      agreed_amount: money && pricing === 'agreed' ? f.agreed_amount || '0' : null, ...(id ? { version } : { status, manager_id }),
    });
  });
  const submit = () => void attempt(async () => {
    const r = await save.run();
    if (id) goBack(); else router.replace(`/event/${r.id}`);
  }, id ? 'Event saved' : 'Event created');
  const form = (
    <>
      {full ? (
        <View style={{ gap: gap.l }}>
          <Field label="Event name" value={f.name} onChange={set('name')} placeholder="e.g. Nair wedding reception" />
          <Select label="Customer" value={f.customer_id} shown={e?.customer_name ?? picked?.name} onChange={set('customer_id')} onSearch={setFind} options={customers.map((x) => ({ id: x.id, name: x.name, sub: x.phone }))}
            extra={can('customers.manage') ? (close) => <Button kind="quiet" icon="person-add-outline" title="New customer" onPress={() => { close(); router.push('/customer-form?back=1'); }} /> : undefined} />
          <DateField label="Date" value={f.event_date} onChange={set('event_date')} hint={!id && today && f.event_date && f.event_date < today ? 'This date has already passed.' : undefined} />
        </View>
      ) : <T tone="dim">You can change the venue, time, guests and notes. Ask an administrator to change anything else.</T>}
      <Row style={{ gap: gap.m, alignItems: 'flex-start' }}>
        <View style={{ flex: 1 }}><Field label="Time" value={f.event_time} onChange={set('event_time')} placeholder="7:00 pm" /></View>
        <View style={{ flex: 1 }}><NumberField label="Guests" value={f.guests} onChange={set('guests')} money={false} places={0} /></View>
      </Row>
      <Field label="Location" value={f.location} onChange={set('location')} />
      {full ? <View style={{ gap: gap.s }}><T kind="small" tone="dim">Type of event</T><Chips options={TYPES.map((t) => [t, t] as const)} value={f.event_type} onChange={set('event_type')} /></View> : null}
      {full && money ? (
        <Section title="Price">
          <Card>
            <Segments options={[['items', 'From item list'], ['agreed', 'Agreed amount']]} value={f.pricing} onChange={set('pricing')} />
            {f.pricing === 'agreed' ? <NumberField big label="Agreed amount" value={f.agreed_amount} onChange={set('agreed_amount')} /> : <T kind="small" tone="dim">The price is added up from the items you put on this event.</T>}
            <Row style={{ gap: gap.m, alignItems: 'flex-start' }}>
              <View style={{ flex: 1 }}><NumberField label="Extra charges" value={f.additional_charges} onChange={set('additional_charges')} /></View>
              <View style={{ flex: 1 }}><NumberField label="Discount" value={f.discount} onChange={set('discount')} /></View>
            </Row>
          </Card>
        </Section>
      ) : null}
      {!id ? <View style={{ gap: gap.s }}><T kind="small" tone="dim">Status</T><Chips options={[['inquiry', 'Enquiry'], ['quotation_pending', 'Quotation'], ['confirmed', 'Confirmed']]} value={f.status} onChange={set('status')} /></View> : null}
      {can('events.assign') && full ? <>
        {!id ? <Select label="Event manager" value={f.manager_id} onChange={set('manager_id')} optional="Assign later" placeholder="Assign later" options={people.map((p) => ({ id: p.id, name: p.name, sub: `${p.role} · ${p.open_events || 'no'} open events` }))} /> : null}
        <Select label="Administrator in charge" value={f.admin_id} onChange={set('admin_id')} optional={id ? 'Nobody' : 'Me'} placeholder={id ? 'Nobody' : 'Me'} options={people.map((p) => ({ id: p.id, name: p.name, sub: p.role }))} />
      </> : null}
      <Field label="Description" value={f.description} onChange={set('description')} lines={2} />
      <Field label="Notes" value={f.notes} onChange={set('notes')} lines={3} hint="Menu requests, access, contact on the day" />
    </>
  );
  return (
    <Screen title={id ? 'Edit event' : 'New event'} footer={<Button title={id ? 'Save' : 'Create event'} busy={save.busy} disabled={!f.name.trim() || !f.customer_id || !f.event_date} onPress={submit} />}>
      {id ? <Load q={q}>{form}</Load> : form}
    </Screen>
  );
}
