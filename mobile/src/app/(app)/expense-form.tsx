import { useLocalSearchParams } from 'expo-router';
import { useEffect, useMemo, useRef, useState } from 'react';
import { View } from 'react-native';
import { queryClient, send, useGet, useLookups, useSave, useSession } from '@/lib/api';
import { openFile, pick, upload, type Picked } from '@/lib/files';
import { day, isZero, uuid } from '@/lib/format';
import type { EventView, Expense, List } from '@/lib/types';
import { Button, Card, goBack, Icon, IconButton, Item, LinkText, Load, Row, Screen, T } from '@/ui/base';
import { Chips, DateField, Field, NumberField, Select, Toggle, useForm } from '@/ui/inputs';
import { ask, attempt, Sheet, toast } from '@/ui/overlays';
import { methodOptions, useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

const blank = { event_id: null as string | null, category_id: null as string | null, amount: '', title: '', description: '', quantity: '', expense_date: null as string | null, paid: true, paid_date: null as string | null, payment_method: 'cash', paid_by: '', notes: '' };

/** Amount, category, save. Everything else already has a sensible answer. */
export default function ExpenseForm() {
  const { id, eventId, business } = useLocalSearchParams<{ id?: string; eventId?: string; business?: string }>();
  const can = useCan();
  const me = useSession((s) => s.user);
  const look = useLookups();
  const q = useGet<Expense>(id ? `/expenses/${id}` : null);
  const x = q.data;
  const isBusiness = id ? x?.event_id === null : !!business;
  const loaded = useMemo(() => x && { event_id: x.event_id, category_id: x.category_id, amount: x.amount, title: x.title === x.category?.name ? '' : x.title, description: x.description, quantity: x.quantity ?? '',
    expense_date: x.expense_date, paid: !!x.paid_date, paid_date: x.paid_date, payment_method: x.payment_method, paid_by: x.paid_by, notes: x.notes }, [x]);
  const { f, set, setF } = useForm({ ...blank, event_id: eventId ?? null }, loaded);
  useEffect(() => {
    if (!id && look?.today) setF((o) => ({ ...o, expense_date: o.expense_date ?? look.today }));
  }, [id, look?.today, setF]);

  const events = useGet<List<EventView>>(!id && !isBusiness && '/events?status=confirmed,in_progress,completed&limit=100').data?.data;
  // With only one event to choose from, choose it.
  useEffect(() => { if (!id && events?.length === 1) setF((o) => ({ ...o, event_id: o.event_id ?? events[0]!.id })); }, [id, events, setF]);
  const cats = (look?.expense_categories ?? []).filter((c) => (c.is_active && c.scope !== (isBusiness ? 'event' : 'business')) || c.id === f.category_id);
  const [more, setMore] = useState(!!id);
  const [adding, setAdding] = useState(false);
  const [files, setFiles] = useState<Picked[]>([]);
  const key = useRef(uuid()); // the same tap sent twice is saved once
  const editable = !id || (isBusiness ? can('business_expenses.manage') : can('expenses.update') && (can('events.view_all') || x?.recorded_by === me?.id));
  const canDelete = !!id && (isBusiness ? can('business_expenses.manage') : can('expenses.delete'));

  const save = useSave(async () => {
    const { paid, ...rest } = f;
    const body = { ...rest, quantity: f.quantity || null, paid_date: paid ? f.paid_date ?? f.expense_date : null, ...(id ? {} : { client_key: key.current }) };
    const saved = await send<Expense>(id ? 'PUT' : 'POST', id ? `/expenses/${id}` : '/expenses', body);
    let failed = 0;
    for (const file of files) await upload('expense', saved.id, file).catch(() => { failed++; });
    return failed;
  });
  const submit = async () => {
    let failed = 0;
    if (await attempt(async () => { failed = await save.run(); })) {
      toast(failed ? "Expense saved, but the receipt didn't upload. Open it to try again." : 'Expense saved', failed > 0);
      goBack();
    }
  };
  const attach = async (from: 'camera' | 'photos' | 'files') => {
    setAdding(false);
    // Lets the sheet close first: iOS can't open the camera on top of it.
    await new Promise((r) => setTimeout(r, 400));
    await attempt(async () => {
      const p = await pick(from);
      if (!p) return;
      if (id) { await upload('expense', id, p); await queryClient.invalidateQueries(); toast('Receipt added'); } else setFiles((o) => [...o, p]);
    });
  };
  const remove = async () => {
    const r = await ask({ title: 'Delete this expense?', message: 'It leaves every total. The activity log keeps a record.', confirm: 'Delete', danger: true, reason: 'optional' });
    if (r !== null && (await attempt(() => send('DELETE', `/expenses/${id}?reason=${encodeURIComponent(r)}`).finally(() => void queryClient.invalidateQueries()), 'Expense deleted'))) goBack();
  };

  const form = (
    <>
      <NumberField big label="Amount" value={f.amount} onChange={set('amount')} autoFocus={!id} />
      {!isBusiness && !id ? <Select label="Event" value={f.event_id} onChange={set('event_id')} options={(events ?? []).map((e) => ({ id: e.id, name: e.name, sub: `${day(e.event_date)} · ${e.customer_name}` }))} /> : null}
      <View style={{ gap: gap.s }}><T kind="small" tone="dim">Category</T><Chips wrap options={cats.map((c) => [c.id, c.name] as const)} value={f.category_id} onChange={set('category_id')} /></View>
      <Field label="What was it for? (optional)" value={f.title} onChange={set('title')} placeholder="e.g. Extra gas cylinder" />
      <View style={{ gap: gap.s }}>
        <T kind="small" tone="dim">Receipt</T>
        {files.map((p, i) => <Row key={p.uri} style={{ justifyContent: 'space-between' }}><Icon name="attach" /><T lines={1} style={{ flex: 1 }}>{p.name}</T><IconButton icon="close" name="Remove receipt" onPress={() => setFiles((o) => o.filter((_, n) => n !== i))} /></Row>)}
        {x?.attachments.length ? <Card flush>{x.attachments.map((a, i) => <Item key={a.id} icon={a.content_type === 'application/pdf' ? 'document-outline' : 'image-outline'} title={a.filename} last={i === x.attachments.length - 1} onPress={() => void attempt(() => openFile(`/files/${a.id}`, a.filename, 'view'))}
          right={editable ? <IconButton icon="trash-outline" name="Remove receipt" onPress={() => void (async () => { if ((await ask({ title: 'Remove this receipt?', confirm: 'Remove', danger: true })) !== null) await attempt(async () => { await send('DELETE', `/files/${a.id}`); await queryClient.invalidateQueries(); }); })()} /> : undefined} />)}</Card> : null}
        {editable ? <Button kind="quiet" icon="camera-outline" title="Add photo or PDF" onPress={() => setAdding(true)} /> : null}
      </View>
      <Toggle label="Already paid" hint={f.paid ? undefined : 'It will show as a bill to pay'} value={f.paid} onChange={set('paid')} />
      {more ? <>
        <DateField label="Date of expense" value={f.expense_date} onChange={set('expense_date')} />
        {f.paid ? <>
          <DateField label="Date paid" value={f.paid_date ?? f.expense_date} onChange={set('paid_date')} max={look?.today} />
          <View style={{ gap: gap.s }}><T kind="small" tone="dim">Paid with</T><Chips options={methodOptions(look?.payment_methods)} value={f.payment_method} onChange={set('payment_method')} /></View>
          <Field label="Paid by" value={f.paid_by} onChange={set('paid_by')} />
        </> : null}
        <NumberField label="Quantity (optional)" value={f.quantity} onChange={set('quantity')} money={false} places={3} />
        <Field label="Notes" value={f.notes} onChange={set('notes')} lines={2} />
        {x ? <T kind="small" tone="dim">Recorded by {x.recorded_by_name}</T> : null}
      </> : <LinkText onPress={() => setMore(true)}>Date, payment method and notes</LinkText>}
      {canDelete ? <Button kind="danger" icon="trash-outline" title="Delete expense" onPress={() => void remove()} /> : null}
      <Sheet open={adding} onClose={() => setAdding(false)} title="Add receipt">
        <View style={{ marginHorizontal: -gap.l }}>
          <Item icon="camera-outline" title="Take a photo" onPress={() => void attach('camera')} />
          <Item icon="images-outline" title="Choose from photos" onPress={() => void attach('photos')} />
          <Item icon="document-outline" title="Choose a file" last onPress={() => void attach('files')} />
        </View>
      </Sheet>
    </>
  );
  return (
    <Screen title={id ? 'Expense' : isBusiness ? 'Business expense' : 'Event expense'}
      footer={editable ? <Button kind={id ? 'primary' : 'action'} title="Save expense" busy={save.busy} disabled={isZero(f.amount) || !f.category_id || (!isBusiness && !f.event_id) || !f.expense_date} onPress={() => void submit()} /> : undefined}>
      {id ? <Load q={q}>{form}</Load> : form}
    </Screen>
  );
}
