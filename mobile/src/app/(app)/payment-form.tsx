import { useLocalSearchParams } from 'expo-router';
import { useEffect, useMemo, useRef, useState } from 'react';
import { View } from 'react-native';
import { send, useGet, useLookups, useSave } from '@/lib/api';
import { day, inr, isZero, uuid } from '@/lib/format';
import type { EventView, List, Payment } from '@/lib/types';
import { Button, goBack, LinkText, Screen, T } from '@/ui/base';
import { Chips, DateField, Field, NumberField, Select, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { methodOptions } from '@/ui/shared';
import { gap } from '@/ui/theme';

export default function PaymentForm() {
  const p = useLocalSearchParams<{ eventId?: string; kind?: string; correct?: string }>();
  const look = useLookups();
  const old = useGet<Payment[]>(p.correct ? `/events/${p.eventId}/payments` : null).data?.find((x) => x.id === p.correct);
  const loaded = useMemo(() => old && { event_id: old.event_id as string | null, kind: old.kind as string, amount: old.amount, payment_date: old.payment_date as string | null, method: old.method, reference: old.reference, notes: old.notes }, [old]);
  const { f, set, setF } = useForm({ event_id: p.eventId ?? null, kind: p.kind ?? 'advance', amount: '', payment_date: null as string | null, method: 'cash', reference: '', notes: '' }, loaded);
  const [reason, setReason] = useState('');
  const events = useGet<List<EventView>>(!p.eventId && '/events?status=inquiry,quotation_pending,confirmed,in_progress,completed&limit=100').data?.data ?? [];
  const e = useGet<EventView>(f.event_id && `/events/${f.event_id}`).data;
  useEffect(() => { if (look?.today) setF((o) => ({ ...o, payment_date: o.payment_date ?? look.today })); }, [look?.today, setF]);
  // The first payment is usually an advance, later ones the balance.
  const paid = e?.financials?.collected;
  useEffect(() => { if (!p.kind && !p.correct && paid !== undefined) setF((o) => ({ ...o, kind: isZero(paid) ? 'advance' : 'payment' })); }, [paid, p.kind, p.correct, setF]);
  const key = useRef(uuid());
  const refund = f.kind === 'refund';
  const save = useSave(() => {
    const { event_id, ...body } = f;
    return p.correct ? send('POST', `/events/${event_id}/payments/${p.correct}/correct`, { reason, replacement: body })
      : send('POST', `/events/${event_id}/payments`, { ...body, client_key: key.current });
  });
  const due = refund ? paid : e?.financials?.outstanding;
  return (
    <Screen title={p.correct ? 'Correct payment' : refund ? 'Refund customer' : 'Customer payment'}
      footer={<Button kind={refund ? 'danger' : 'action'} title={p.correct ? 'Save correction' : refund ? 'Record refund' : 'Record payment'} busy={save.busy}
        disabled={isZero(f.amount) || !f.event_id || !f.payment_date || (!!p.correct && (!reason.trim() || !old))} onPress={() => void attempt(async () => { await save.run(); goBack(); }, p.correct ? 'Payment corrected' : refund ? 'Refund recorded' : 'Payment recorded')} />}>
      {p.eventId ? (e ? <View><T kind="head">{e.name}</T><T tone="dim">{e.customer_name}</T></View> : null)
        : <Select label="Event" value={f.event_id} onChange={set('event_id')} options={events.map((x) => ({ id: x.id, name: x.name, sub: `${day(x.event_date)} · ${x.customer_name}${x.financials ? ` · owes ${inr(x.financials.outstanding)}` : ''}` }))} />}
      <View style={{ gap: gap.s }}>
        <NumberField big label="Amount" value={f.amount} onChange={set('amount')} autoFocus={!!p.eventId && !p.correct} />
        {due && !isZero(due) && !p.correct ? <LinkText onPress={() => set('amount')(due)}>{refund ? `Everything paid: ${inr(due)}` : `Full balance: ${inr(due)}`}</LinkText> : null}
      </View>
      {refund ? null : <View style={{ gap: gap.s }}><T kind="small" tone="dim">Type</T><Chips options={[['advance', 'Advance'], ['payment', 'Payment']]} value={f.kind} onChange={set('kind')} /></View>}
      <View style={{ gap: gap.s }}><T kind="small" tone="dim">{refund ? 'Paid back by' : 'Received by'}</T><Chips options={methodOptions(look?.payment_methods)} value={f.method} onChange={set('method')} /></View>
      <DateField label="Date" value={f.payment_date} onChange={set('payment_date')} max={look?.today} />
      <Field label="Reference (optional)" value={f.reference} onChange={set('reference')} placeholder="UPI or cheque number" />
      <Field label="Notes (optional)" value={f.notes} onChange={set('notes')} />
      {p.correct ? <Field label="Why is this being corrected?" value={reason} onChange={setReason} hint="The original entry stays in the history." /> : null}
    </Screen>
  );
}
