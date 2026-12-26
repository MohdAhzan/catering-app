import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { send, useGet, useSave } from '@/lib/api';
import { openFile } from '@/lib/files';
import { day, inr, isNeg, isZero, when } from '@/lib/format';
import type { Change, Invoice, InvoiceRevision } from '@/lib/types';
import { Changes } from '@/ui/audit';
import { Amount, Badge, Button, Card, Icon, Item, Line, LinkText, Load, Row, Screen, Section, T } from '@/ui/base';
import { Chips, Field } from '@/ui/inputs';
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
  const issued = v?.status === 'issued';
  const mayRevise = can('invoices.update') && (!issued || can('invoices.finalize')) && v?.status !== 'cancelled';
  const pdf = async (rev: InvoiceRevision | undefined) => {
    if (!v || !rev) return;
    setPrinting(true);
    await attempt(() => openFile(`/invoices/${id}/pdf?revision=${rev.revision}`, `${v.number}-v${rev.revision}.pdf`));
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
              <Row><Icon name="alert-circle-outline" color={c.warn} /><T tone="warn" style={{ flex: 1 }}>The event, its payments or customer details changed after this version.</T></Row>
              {mayRevise ? <Button title={issued ? 'Make a new version' : 'Update draft'} busy={act.busy} onPress={issued ? openEdit : () => void attempt(() => act.run('revise', {}), 'Draft updated')} /> : null}
            </Card>
          ) : null}
          <Card>
            {d.lines.map((l, i) => <Row key={i} style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}><View style={{ flex: 1 }}><T>{l.name}</T><T kind="small" tone="dim" num>{l.quantity} {l.unit}{d.pricing === 'items' ? ` × ${inr(l.unit_price)}` : ''}</T></View>{d.pricing === 'items' ? <Amount v={l.total} /> : null}</Row>)}
            <View style={{ height: 1, backgroundColor: c.line }} />
            <Line k={d.pricing === 'agreed' ? 'Agreed price' : 'Subtotal'}><Amount v={d.subtotal} /></Line>
            {isZero(d.additional_charges) ? null : <Line k="Additional charges"><Amount v={d.additional_charges} /></Line>}
            {isZero(d.discount) ? null : <Line k="Discount"><Amount v={'-' + d.discount} /></Line>}
            <Line k="Total" strong><Amount v={d.total} kind="head" /></Line>
            {isZero(d.advances) ? null : <Line k="Advance paid"><Amount v={'-' + d.advances} /></Line>}
            {isZero(d.other_payments) ? null : <Line k="Other payments"><Amount v={'-' + d.other_payments} /></Line>}
            {isZero(d.refunds) ? null : <Line k="Refunded"><Amount v={d.refunds} /></Line>}
            <Line k={isNeg(d.balance) ? 'Refund due' : 'Balance due'} strong><Amount v={d.balance.replace('-', '')} kind="head" /></Line>
            {d.terms ? <View><T kind="small" tone="dim">Payment terms</T><T>{d.terms}</T></View> : null}
            {d.notes ? <View><T kind="small" tone="dim">Notes</T><T>{d.notes}</T></View> : null}
          </Card>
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
