import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Linking, View } from 'react-native';
import { send, useGet, useList, useSave } from '@/lib/api';
import { day, inr, isNeg, isZero, label, when } from '@/lib/format';
import type { Audit, EventItem, EventStatus, EventView, Expense, Invoice, List, Payment } from '@/lib/types';
import { Amount, Badge, Button, Card, Empty, goBack, IconButton, Item, Line, LinkText, Load, Row, Screen, Section, T } from '@/ui/base';
import { AuditSheet } from '@/ui/audit';
import { Field, NumberField, Segments } from '@/ui/inputs';
import { ask, attempt, Sheet, toast } from '@/ui/overlays';
import { ExpenseRow, useCan } from '@/ui/shared';
import { gap, useTheme } from '@/ui/theme';

type Tab = 'overview' | 'items' | 'expenses' | 'payments' | 'history';

export default function EventPage() {
  const { id, tab: first } = useLocalSearchParams<{ id: string; tab?: Tab }>();
  const can = useCan();
  const q = useGet<EventView>(`/events/${id}`);
  const e = q.data;
  const [tab, setTab] = useState<Tab>(first ?? 'overview');
  const tabs = ([['overview', 'Summary', true], ['items', 'Items', can('items.view')], ['expenses', 'Costs', can('expenses.view')], ['payments', 'Paid', can('payments.view')], ['history', 'History', true]] as const)
    .filter((t) => t[2]).map(([k, n]) => [k, n] as const);
  const open = !!e && e.status !== 'completed' && e.status !== 'cancelled';
  const footer = !e ? null
    : tab === 'items' && open && can('event_items.manage') ? <Button icon="add" kind="action" title="Add items" onPress={() => router.push(`/event/add-items?id=${id}`)} />
    : (tab === 'expenses' || (tab === 'overview' && !can('payments.create'))) && can('expenses.create') ? <Button icon="add" kind="action" title="Add expense" onPress={() => router.push(`/expense-form?eventId=${id}`)} />
    : tab === 'payments' && can('payments.create') ? <Row><Button icon="add" kind="action" title="Record payment" onPress={() => router.push(`/payment-form?eventId=${id}`)} style={{ flex: 1 }} />{can('payments.update') && !isZero(e.financials?.collected) ? <Button kind="quiet" title="Refund" onPress={() => router.push(`/payment-form?eventId=${id}&kind=refund`)} /> : null}</Row>
    : null;
  return (
    <Screen title="Event" footer={footer}
      right={e && e.status !== 'cancelled' && (can('events.update') || can('events.update_assigned')) ? <IconButton icon="create-outline" name="Edit event" onPress={() => router.push(`/event-form?id=${id}`)} /> : null}>
      <Load q={q}>
        {e ? <>
          <View style={{ gap: gap.s }}>
            <T kind="title">{e.name}</T>
            <T tone="dim">{[day(e.event_date, { weekday: true }), e.event_time, e.location].filter(Boolean).join(' · ')}</T>
            <Row wrap><Badge v={e.status} />{e.financials && e.financials.payment_status !== 'nothing_due' ? <Badge v={e.financials.payment_status} /> : null}</Row>
          </View>
          <Segments options={tabs} value={tab} onChange={setTab} />
          {tab === 'overview' ? <Overview e={e} /> : tab === 'items' ? <Items e={e} open={open} /> : tab === 'expenses' ? <Expenses e={e} /> : tab === 'payments' ? <Payments e={e} /> : <History id={id} />}
        </> : null}
      </Load>
    </Screen>
  );
}

const nextStep: Partial<Record<EventStatus, [EventStatus, string]>> = {
  inquiry: ['confirmed', 'Confirm booking'], quotation_pending: ['confirmed', 'Confirm booking'], confirmed: ['in_progress', 'Start event'], in_progress: ['completed', 'Mark completed'],
};

function Overview({ e }: { e: EventView }) {
  const { c } = useTheme();
  const can = useCan();
  const f = e.financials;
  const [menu, setMenu] = useState(false);
  const [cancel, setCancel] = useState(false);
  const [fee, setFee] = useState('');
  const [why, setWhy] = useState('');
  const invoice = useGet<List<Invoice>>(can('invoices.view') && `/invoices?event_id=${e.id}`).data?.data.find((i) => i.status !== 'cancelled');
  const status = useSave((s: EventStatus, reason: string, cancellation_fee = '0') => send('POST', `/events/${e.id}/status`, { status: s, reason, cancellation_fee }));
  const make = useSave(() => send<Invoice>('POST', `/events/${e.id}/invoice`, {}));
  const remove = useSave((reason: string) => send('DELETE', `/events/${e.id}?reason=${encodeURIComponent(reason)}`));
  const ended = e.status === 'completed' || e.status === 'cancelled';
  const move = async (s: EventStatus) => {
    setMenu(false);
    const reason = ended ? await ask({ title: `Reopen as ${label(s).toLowerCase()}?`, message: 'It will leave the actual profit figures until it is completed again.', confirm: 'Reopen', reason: 'required' }) : '';
    if (reason !== null) await attempt(() => status.run(s, reason), `Event is now ${label(s).toLowerCase()}`);
  };
  const step = nextStep[e.status];
  return (
    <>
      {f ? (
        <Card>
          <Line k={f.price_source === 'agreed' ? 'Agreed price' : e.status === 'cancelled' ? 'Cancellation fee' : 'Price from items'}><Amount v={f.base_amount} /></Line>
          {isZero(f.additional_charges) ? null : <Line k="Additional charges"><Amount v={f.additional_charges} /></Line>}
          {isZero(f.discount) ? null : <Line k="Discount"><Amount v={'-' + f.discount} /></Line>}
          {f.gst_rate && f.gst_inclusive ? <Line k={`GST ${f.gst_rate}% included`}><Amount v={'-' + f.gst} /></Line> : null}
          <Line k="Revenue" strong><Amount v={f.net_revenue} /></Line>
          <Line k="Expenses"><Amount v={f.expenses} /></Line>
          <Line k={f.is_actual ? 'Profit' : 'Estimated profit'} strong><Amount v={f.profit} kind="title" signed /></Line>
          {f.margin ? <Line k="Margin">{f.margin + '%'}</Line> : null}
          <View style={{ height: 1, backgroundColor: c.line }} />
          {f.gst_rate ? <>
            {isZero(f.igst) ? <><Line k="CGST"><Amount v={f.cgst} /></Line><Line k="SGST"><Amount v={f.sgst} /></Line></> : <Line k="IGST"><Amount v={f.igst} /></Line>}
            <Line k="Customer pays, with GST" strong><Amount v={f.total} /></Line>
          </> : null}
          <Line k="Customer has paid"><Amount v={f.collected} /></Line>
          {isZero(f.refund_due) ? <Line k="Still owed" strong><Amount v={f.outstanding} tone={isZero(f.outstanding) ? 'good' : 'warn'} /></Line> : <Line k="Refund due to customer" strong><Amount v={f.refund_due} tone="bad" /></Line>}
          {f.price_source === 'agreed' && !isZero(f.items_total) && f.items_total !== f.base_amount && !ended ? <T kind="small" tone="dim">Items at list price come to {inr(f.items_total)}. The agreed price is used.</T> : null}
        </Card>
      ) : null}
      {can('events.update') && (step || ended) ? (
        <Row>
          {step ? <Button title={step[1]} busy={status.busy} onPress={() => void move(step[0])} style={{ flex: 1 }} /> : null}
          <Button kind="quiet" title={ended ? 'Reopen event' : 'More'} onPress={() => setMenu(true)} style={step ? undefined : { flex: 1 }} />
        </Row>
      ) : null}
      {can('invoices.view') && (invoice || (can('invoices.create') && e.status !== 'cancelled')) ? (
        <Card flush>
          {invoice ? <Item icon="document-text-outline" title={`Invoice ${invoice.number}`} sub={`${label(invoice.status)} · ${inr(invoice.total)}`} last onPress={() => router.push(`/invoice/${invoice.id}`)} />
            : <Item icon="document-text-outline" title="Create invoice" sub="Made from this event's items, price and payments" last onPress={() => void attempt(async () => router.push(`/invoice/${(await make.run()).id}`))} />}
        </Card>
      ) : null}
      <Card flush><Item icon="alarm-outline" title="Remind me" sub="Set a reminder for this event" last onPress={() => router.push(`/reminder-form?eventId=${e.id}`)} /></Card>
      <Section title="Details">
        <Card>
          <Line k="Customer"><LinkText onPress={() => (can('customers.view') ? router.push(`/customer/${e.customer_id}`) : undefined)}>{e.customer_name}</LinkText></Line>
          {e.customer_phone ? <Row style={{ justifyContent: 'space-between' }}><T tone="dim">{e.customer_phone}</T><Button kind="quiet" icon="call-outline" title="Call" onPress={() => void Linking.openURL(`tel:${e.customer_phone}`).catch(() => toast("This device can't make calls", true))} /></Row> : null}
          {e.location ? <Line k="Venue">{e.location}</Line> : null}
          {e.event_type ? <Line k="Type">{e.event_type}</Line> : null}
          {e.guests ? <Line k="Guests">{String(e.guests)}</Line> : null}
          {e.admin ? <Line k="Administrator">{e.admin.name}</Line> : null}
          <Line k="Event manager">{can('events.assign') ? <LinkText onPress={() => router.push(`/event/assign?id=${e.id}`)}>{e.managers.map((m) => m.name).join(', ') || 'Assign someone'}</LinkText> : <T>{e.managers.map((m) => m.name).join(', ') || 'Nobody yet'}</T>}</Line>
          {e.description ? <T>{e.description}</T> : null}
          {e.notes ? <View><T kind="small" tone="dim">Notes</T><T>{e.notes}</T></View> : null}
        </Card>
      </Section>
      <Sheet open={menu} onClose={() => setMenu(false)} title="Change status">
        <View style={{ marginHorizontal: -gap.l }}>
          {(['inquiry', 'quotation_pending', 'confirmed', 'in_progress', 'completed'] as const).filter((s) => s !== e.status).map((s) => <Item key={s} title={label(s)} onPress={() => void move(s)} />)}
          {e.status !== 'cancelled' && can('events.delete') ? <Item title="Cancel event" tone="bad" onPress={() => { setMenu(false); setCancel(true); }} /> : null}
          {can('events.delete') ? <Item title="Delete event" tone="bad" sub="Only for entries made by mistake, with no money recorded" last onPress={() => void (async () => {
            setMenu(false);
            const r = await ask({ title: 'Delete this event?', message: 'The activity log keeps a record.', confirm: 'Delete', danger: true, reason: 'optional' });
            if (r !== null && (await attempt(() => remove.run(r), 'Event deleted'))) goBack();
          })()} /> : null}
        </View>
      </Sheet>
      <Sheet open={cancel} onClose={() => setCancel(false)} title="Cancel this event?" footer={
        <Button kind="danger" title="Cancel event" busy={status.busy} disabled={!why.trim()} onPress={() => void attempt(async () => { await status.run('cancelled', why, fee || '0'); setCancel(false); }, 'Event cancelled')} />}>
        <T tone="dim">Revenue becomes only what you keep. Expenses already recorded still count.</T>
        <Field label="Reason" value={why} onChange={setWhy} />
        {f ? <NumberField label="Amount the business keeps" value={fee} onChange={setFee} hint={`Customer has paid ${inr(f?.collected)}. Leave 0 to refund it all.`} /> : null}
      </Sheet>
    </>
  );
}

function Items({ e, open }: { e: EventView; open: boolean }) {
  const can = useCan();
  const q = useGet<EventItem[]>(`/events/${e.id}/items`);
  const [edit, setEdit] = useState<EventItem | null>(null);
  const [qty, setQty] = useState('');
  const [price, setPrice] = useState('');
  const save = useSave((body?: object) => send(body ? 'PUT' : 'DELETE', `/events/${e.id}/items/${edit!.id}`, body));
  const editable = open && can('event_items.manage');
  const rows = q.data ?? [];
  return (
    <Load q={q}>
      <Card flush>
        {rows.length ? rows.map((it, i) => (
          <Item key={it.id} title={it.name} last={i === rows.length - 1} sub={`${it.quantity} ${it.unit} × ${inr(it.unit_price)}${it.unit_price !== it.catalog_price ? ` (list ${inr(it.catalog_price)})` : ''}`}
            right={<Amount v={it.total} />} onPress={editable ? () => { setEdit(it); setQty(it.quantity); setPrice(it.unit_price); } : undefined} />
        )) : <Empty icon="restaurant-outline" title="No items yet" body="Add dishes and services from the catalog." />}
      </Card>
      {e.financials && rows.length ? <Line k="Items total" strong><Amount v={e.financials.items_total} kind="head" /></Line> : null}
      <Sheet open={!!edit} onClose={() => setEdit(null)} title={edit?.name ?? ''} footer={
        <Row>
          <Button kind="danger" title="Remove" onPress={() => void attempt(async () => { await save.run(); setEdit(null); }, 'Item removed')} />
          <Button title="Save" busy={save.busy} disabled={isZero(qty) || !price} style={{ flex: 1 }} onPress={() => void attempt(async () => { await save.run({ quantity: qty, notes: edit!.notes, ...(can('event_items.override_price') ? { unit_price: price } : {}) }); setEdit(null); }, 'Item updated')} />
        </Row>}>
        <NumberField label={`Quantity (${edit?.unit})`} value={qty} onChange={setQty} money={false} places={3} big />
        {can('event_items.override_price') ? <NumberField label={`Price per ${edit?.unit}`} value={price} onChange={setPrice} hint={`Catalog price was ${inr(edit?.catalog_price)}. Changing it here affects this event only.`} /> : null}
      </Sheet>
    </Load>
  );
}

function Expenses({ e }: { e: EventView }) {
  const q = useList<Expense>(`/expenses?event_id=${e.id}`);
  return (
    <Load q={q}>
      {q.total ? <Line k="Total spent" strong><Amount v={q.sum} kind="title" /></Line> : null}
      <Card flush>{q.rows.length ? q.rows.map((x, i) => <ExpenseRow key={x.id} x={x} last={i === q.rows.length - 1} />) : <Empty icon="receipt-outline" title="No expenses yet" body="Record groceries, labour, transport and anything unexpected." />}</Card>
      {q.hasNextPage ? <Button kind="quiet" title="Show more" busy={q.isFetchingNextPage} onPress={() => void q.fetchNextPage()} /> : null}
    </Load>
  );
}

function Payments({ e }: { e: EventView }) {
  const can = useCan();
  const q = useGet<Payment[]>(`/events/${e.id}/payments`);
  const [at, setAt] = useState<Payment | null>(null);
  const undo = useSave((p: Payment, reason: string) => send('POST', `/events/${e.id}/payments/${p.id}/correct`, { reason }));
  const rows = q.data ?? [];
  const f = e.financials;
  return (
    <Load q={q}>
      {f ? <Card><Line k={f.gst_rate ? 'Price with GST' : 'Price'}><Amount v={f.total} /></Line><Line k="Paid"><Amount v={f.collected} /></Line><Line k={isZero(f.refund_due) ? 'Still owed' : 'Refund due'} strong><Amount v={isZero(f.refund_due) ? f.outstanding : f.refund_due} kind="title" /></Line></Card> : null}
      <Card flush>
        {rows.length ? rows.map((p, i) => (
          <Item key={p.id} title={p.kind === 'reversal' ? 'Correction' : label(p.kind)} last={i === rows.length - 1} dim={!!p.reversed_by_id || p.kind === 'reversal'}
            sub={[day(p.payment_date), label(p.method), p.reference, p.reversed_by_id && 'Cancelled by a correction', p.kind === 'reversal' && p.notes, p.received_by_name].filter(Boolean).join(' · ')}
            right={<Amount v={p.signed} tone={isNeg(p.signed) ? 'bad' : 'text'} />} onPress={can('payments.update') && !p.reversed_by_id && p.kind !== 'reversal' ? () => setAt(p) : undefined} />
        )) : <Empty icon="cash-outline" title="No payments yet" />}
      </Card>
      <Sheet open={!!at} onClose={() => setAt(null)} title={at ? `${label(at.kind)} of ${inr(at.amount)}` : ''}>
        <T tone="dim">Payments are never edited, so there is always a full record. A correction cancels this entry and keeps both.</T>
        <Button title="Enter the correct details" onPress={() => { const p = at!; setAt(null); router.push(`/payment-form?eventId=${e.id}&correct=${p.id}`); }} />
        <Button kind="danger" title="Cancel this entry" onPress={() => void (async () => {
          const p = at!;
          setAt(null);
          const r = await ask({ title: 'Cancel this payment entry?', message: `${inr(p.amount)} on ${day(p.payment_date)}`, confirm: 'Cancel entry', danger: true, reason: 'required' });
          if (r !== null) await attempt(() => undo.run(p, r), 'Entry cancelled');
        })()} />
      </Sheet>
    </Load>
  );
}

function History({ id }: { id: string }) {
  const q = useGet<Audit[]>(`/events/${id}/activity?limit=200`);
  const [at, setAt] = useState<Audit | null>(null);
  const rows = q.data ?? [];
  return (
    <Load q={q}>
      <Card flush>{rows.map((a, i) => <Item key={a.id} title={a.summary} sub={`${a.user_name} · ${when(a.created_at)}`} last={i === rows.length - 1} onPress={() => setAt(a)} />)}</Card>
      <AuditSheet entry={at} onClose={() => setAt(null)} />
    </Load>
  );
}
