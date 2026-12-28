import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { qs, send, useGet, useLookups, useSave } from '@/lib/api';
import { openFile } from '@/lib/files';
import { day, inr, isNeg, isZero, when } from '@/lib/format';
import type { Change, Drawing, EventView, Invoice, InvoiceRevision, Layout } from '@/lib/types';
import { Changes } from '@/ui/audit';
import { Amount, Badge, Button, Card, Icon, IconButton, Item, Line, LinkText, Load, Row, Screen, Section, T } from '@/ui/base';
import { Chips, Field } from '@/ui/inputs';
import { LAYOUTS, Paper } from '@/ui/paper';
import { ask, attempt, Sheet } from '@/ui/overlays';
import { useCan } from '@/ui/shared';
import { gap, useTheme } from '@/ui/theme';

export default function InvoicePage() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { c } = useTheme();
  const can = useCan();
  const q = useGet<Invoice>(`/invoices/${id}`);
  const v = q.data;
  const d = v?.doc;
  const act = useSave((path: string, body: object) => send<Invoice>('POST', `/invoices/${id}/${path}`, body));
  const [printing, setPrinting] = useState(false);
  const [edit, setEdit] = useState(false);
  const [notes, setNotes] = useState('');
  const [terms, setTerms] = useState('');
  const [reason, setReason] = useState('');
  const [at, setAt] = useState<InvoiceRevision | null>(null);
  const look = useLookups();
  const [picked, setPicked] = useState<Layout | null>(null);
  const layout = picked ?? look?.invoice_layout ?? 'modern';
  const issued = v?.status === 'issued';
  const mayRevise = can('invoices.update') && (!issued || can('invoices.finalize')) && v?.status !== 'cancelled';
  const pdf = async (rev: InvoiceRevision | undefined) => {
    if (!v || !rev) return;
    setPrinting(true);
    await attempt(() => openFile(`/invoices/${id}/pdf${qs({ revision: rev.revision, layout })}`, `${v.number}-v${rev.revision}.pdf`));
    setPrinting(false);
  };
  const openEdit = () => { setNotes(d?.notes ?? ''); setTerms(d?.terms ?? ''); setReason(''); setEdit(true); };
  const issue = async () => {
    if ((await ask({ title: 'Finalize this invoice?', message: `${v?.number} for ${inr(v?.total)}. After this, any change is saved as a new version with a reason.`, confirm: 'Finalize' })) !== null) await attempt(() => act.run('finalize', {}), 'Invoice issued');
  };
  const cancel = async () => {
    const r = await ask({ title: 'Cancel this invoice?', message: 'Its number stays used. You can then create a new invoice for the event.', confirm: 'Cancel invoice', danger: true, reason: 'required' });
    if (r !== null) await attempt(() => act.run('cancel', { reason: r }), 'Invoice cancelled');
  };
  return (
    <Screen title={v?.number ?? 'Invoice'} footer={v ? (
      <Row>
        {can('invoices.print') ? <Button kind={v.status === 'draft' ? 'quiet' : 'primary'} icon="share-outline" title="Share or print" busy={printing} onPress={() => void pdf(v.revisions?.[0])} style={{ flex: 1 }} /> : null}
        {v.status === 'draft' && can('invoices.finalize') ? <Button kind="action" title="Finalize" busy={act.busy} disabled={v.outdated} onPress={() => void issue()} style={{ flex: 1 }} /> : null}
      </Row>) : undefined}>
      <Load q={q}>
        {v && d ? <>
          <View style={{ gap: gap.s }}>
            <Row style={{ justifyContent: 'space-between' }}><Badge v={v.status} /><T kind="small" tone="dim">Version {v.current_revision}</T></Row>
            <Amount v={d.total} kind="hero" />
            <T tone="dim">{v.customer_name} · {day(d.invoice_date)}</T>
            <LinkText onPress={() => router.push(`/event/${v.event_id}`)}>{v.event_name}</LinkText>
            {v.cancel_reason ? <T tone="bad">Cancelled: {v.cancel_reason}</T> : null}
          </View>
          {v.outdated ? (
            <Card style={{ backgroundColor: c.warnSoft, borderColor: c.warnSoft }}>
              <Row><Icon name="alert-circle-outline" color={c.warn} /><T tone="warn" style={{ flex: 1 }}>The event, a payment, the customer or your company details changed after this version.</T></Row>
              {mayRevise ? <Button title={issued ? 'Make a new version' : 'Update draft'} busy={act.busy} onPress={issued ? openEdit : () => void attempt(() => act.run('revise', {}), 'Draft updated')} /> : null}
            </Card>
          ) : null}
          <Missing v={v} />
          {can('invoices.print') ? <Preview v={v} layout={layout} onLayout={setPicked} /> : null}
          <Section title="Details"><Card>
            <View style={{ gap: gap.m }}>
              {([['From', d.business], ['Billed to', d.customer]] as const).map(([k, p]) => (
                <View key={k}><T kind="small" tone="dim">{k}</T><T kind="strong">{p.name}</T>{[p.address, p.phone, p.email, d.gst && p.tax_id ? `GSTIN ${p.tax_id}` : ''].filter(Boolean).map((x) => <T key={x} kind="small" tone="dim">{x}</T>)}</View>
              ))}
              <View><T kind="small" tone="dim">Event</T><T kind="strong">{d.event.name}</T><T kind="small" tone="dim">{day(d.event.date, { weekday: true })}{d.event.guests ? ` · ${d.event.guests} guests` : ''}</T>{d.event.location ? <T kind="small" tone="dim">{d.event.location}</T> : null}</View>
            </View>
            <View style={{ height: 1, backgroundColor: c.line }} />
            {d.lines.map((l, i) => <Row key={i} style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}><View style={{ flex: 1 }}><T>{l.name}</T><T kind="small" tone="dim" num>{l.quantity} {l.unit}{d.pricing === 'items' ? ` × ${inr(l.unit_price)}` : ''}</T></View>{d.pricing === 'items' ? <Amount v={l.total} /> : null}</Row>)}
            <View style={{ height: 1, backgroundColor: c.line }} />
            <Line k={d.pricing === 'agreed' ? 'Agreed price' : 'Subtotal'}><Amount v={d.subtotal} /></Line>
            {isZero(d.additional_charges) ? null : <Line k="Additional charges"><Amount v={d.additional_charges} /></Line>}
            {isZero(d.discount) ? null : <Line k="Discount"><Amount v={'-' + d.discount} /></Line>}
            {d.gst ? <>
              <Line k="Taxable value"><Amount v={d.gst.taxable} /></Line>
              {isZero(d.gst.igst) ? <><Line k={`CGST ${Number(d.gst.rate) / 2}%`}><Amount v={d.gst.cgst} /></Line><Line k={`${d.gst.state_tax} ${Number(d.gst.rate) / 2}%`}><Amount v={d.gst.sgst} /></Line></> : <Line k={`IGST ${d.gst.rate}%`}><Amount v={d.gst.igst} /></Line>}
            </> : null}
            <Line k="Total" strong><Amount v={d.total} kind="head" /></Line>
            {isZero(d.advances) ? null : <Line k="Advance paid"><Amount v={'-' + d.advances} /></Line>}
            {isZero(d.other_payments) ? null : <Line k="Other payments"><Amount v={'-' + d.other_payments} /></Line>}
            {isZero(d.refunds) ? null : <Line k="Refunded"><Amount v={d.refunds} /></Line>}
            <Line k={isNeg(d.balance) ? 'Refund due' : 'Balance due'} strong><Amount v={d.balance.replace('-', '')} kind="head" /></Line>
            {d.gst ? <T kind="small" tone="dim">{d.gst.inclusive ? 'Prices include GST. ' : ''}SAC {d.gst.sac} · Place of supply {d.gst.place_of_supply}</T> : null}
            {d.terms ? <View><T kind="small" tone="dim">Payment terms</T><T>{d.terms}</T></View> : null}
            {d.payment_details ? <View><T kind="small" tone="dim">Payment details</T><T>{d.payment_details}</T></View> : null}
            {d.notes ? <View><T kind="small" tone="dim">Notes</T><T>{d.notes}</T></View> : null}
          </Card></Section>
          {mayRevise ? <Row><Button kind="quiet" title="Edit notes" onPress={openEdit} style={{ flex: 1 }} />{can('invoices.finalize') ? <Button kind="danger" title="Cancel invoice" onPress={() => void cancel()} /> : null}</Row> : null}
          <Section title="Version history">
            <Card flush>{v.revisions?.map((r, i) => <Item key={r.id} title={`Version ${r.revision} · ${inr(r.total)}`} last={i === v.revisions!.length - 1} onPress={() => setAt(r)}
              sub={<View><T kind="small" tone="dim">{r.user_name} ({r.user_role}) · {when(r.created_at)}</T>{r.reason ? <T kind="small">{r.reason}</T> : null}</View>} />)}</Card>
          </Section>
          <Sheet open={edit} onClose={() => setEdit(false)} title={issued ? 'New version' : 'Edit draft'} footer={
            <Button title={issued ? 'Issue new version' : 'Save draft'} busy={act.busy} disabled={issued && !reason.trim()} onPress={() => void attempt(async () => { await act.run('revise', { notes, terms, reason }); setEdit(false); }, issued ? 'New version issued' : 'Draft saved')} />}>
            {v.outdated ? <T tone="dim">Items, prices and payments will be brought up to date with the event.</T> : null}
            <Field label="Notes" value={notes} onChange={setNotes} lines={2} />
            <Field label="Payment terms" value={terms} onChange={setTerms} lines={2} />
            {issued ? <Field label="Reason for the change" value={reason} onChange={setReason} hint="Kept in the version history" /> : null}
          </Sheet>
          <Version invoice={v} at={at} onClose={() => setAt(null)} onPrint={can('invoices.print') ? pdf : undefined} />
        </> : null}
      </Load>
    </Screen>
  );
}

/** The page itself, in whichever layout is chosen. Sharing uses the same one. */
function Preview({ v, layout, onLayout }: { v: Invoice; layout: Layout; onLayout: (l: Layout) => void }) {
  const { c } = useTheme();
  const q = useGet<Drawing>(`/invoices/${v.id}/preview${qs({ layout, revision: v.current_revision })}`);
  return (
    <Section title="Invoice" action={<IconButton icon="expand-outline" name="Open full screen" onPress={() => router.push(`/invoice/view${qs({ id: v.id, layout, revision: v.current_revision })}` as never)} />}>
      <Chips options={LAYOUTS} value={layout} onChange={onLayout} />
      <Load q={q}>{q.data ? <>
        <View style={{ borderWidth: 1, borderColor: c.line, borderRadius: 5 }}><Paper d={q.data} label={`Invoice ${v.number} as it prints`} /></View>
        {q.data.unprintable ? <T kind="small" tone="warn">Malayalam and other Indian letters can’t be printed in the PDF yet. Write names and addresses in English letters.</T> : null}
      </> : null}</Load>
    </Section>
  );
}

/** What a proper invoice needs and this one lacks, each with the page to add it on. */
function Missing({ v }: { v: Invoice }) {
  const can = useCan();
  const d = v.doc;
  const event = useGet<EventView>(v.status !== 'cancelled' && `/events/${v.event_id}`).data;
  if (!d || !event) return null;
  const rows = [
    can('settings.manage') && !(d.business.address && d.business.phone) && ['Your company address and phone', '/settings'],
    can('customers.manage') && !d.customer.address && ['Customer’s address', `/customer-form?id=${event.customer_id}`],
    can('events.update') && !d.event.location && ['Venue of the event', `/event-form?id=${v.event_id}`],
  ].filter((x) => !!x) as [string, string][];
  if (!rows.length) return null;
  return (
    <Section title="Missing from this invoice">
      <Card flush>{rows.map(([t, to], i) => <Item key={to} icon="add-circle-outline" title={t} last={i === rows.length - 1} onPress={() => router.push(to as never)} />)}</Card>
      <T kind="small" tone="dim">{v.status === 'draft' ? 'Once added, tap Update draft.' : 'Once added, make a new version.'}</T>
    </Section>
  );
}

function Version({ invoice, at, onClose, onPrint }: { invoice: Invoice; at: InvoiceRevision | null; onClose: () => void; onPrint?: (r: InvoiceRevision) => Promise<void> }) {
  const [base, setBase] = useState<string | null>(null);
  const others = (invoice.revisions ?? []).filter((r) => at && r.revision < at.revision);
  const from = base && others.some((r) => String(r.revision) === base) ? base : at && at.revision > 1 ? String(at.revision - 1) : null;
  const q = useGet<Change[]>(at && from && `/invoices/${invoice.id}/compare?from=${from}&to=${at.revision}`);
  return (
    <Sheet open={!!at} onClose={() => { setBase(null); onClose(); }} title={at ? `Version ${at.revision}` : ''} footer={onPrint && at ? <Button kind="quiet" icon="share-outline" title="Share or print this version" onPress={() => { const r = at; onClose(); setTimeout(() => void onPrint(r), 400); }} /> : undefined}>
      {at ? <T tone="dim">{at.user_name} ({at.user_role}), {new Date(at.created_at).toLocaleString()}</T> : null}
      {at?.reason ? <T>{at.reason}</T> : null}
      {others.length > 1 ? <View style={{ gap: gap.s }}><T kind="small" tone="dim">Compare with</T><Chips options={others.map((r) => [String(r.revision), `Version ${r.revision}`] as const)} value={from} onChange={setBase} /></View> : null}
      {from ? <Load q={q}><Changes rows={q.data ?? []} /></Load> : <T tone="dim">This is the first version.</T>}
    </Sheet>
  );
}
