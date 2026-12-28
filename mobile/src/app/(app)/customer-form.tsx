import { router, useLocalSearchParams } from 'expo-router';
import { useMemo } from 'react';
import { send, useGet, useSave } from '@/lib/api';
import type { Customer } from '@/lib/types';
import { Button, goBack, Screen } from '@/ui/base';
import { Field, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';

const blank = { name: '', phone: '', email: '', address: '', notes: '', tax_id: '' };

export default function CustomerForm() {
  const { id, back } = useLocalSearchParams<{ id?: string; back?: string }>();
  const d = useGet<Customer>(id ? `/customers/${id}` : null).data;
  const loaded = useMemo(() => d && { name: d.name, phone: d.phone, email: d.email, address: d.address, notes: d.notes, tax_id: d.tax_id }, [d]);
  const { f, set } = useForm(blank, loaded);
  const save = useSave(() => send<Customer>(id ? 'PUT' : 'POST', id ? `/customers/${id}` : '/customers', f));
  const submit = () => void attempt(async () => {
    const r = await save.run();
    if (back) router.dismissTo(`/event-form?customerId=${r.id}`); // returns to the event being created
    else if (id) goBack();
    else router.replace(`/customer/${r.id}`);
  }, 'Customer saved');
  return (
    <Screen title={id ? 'Edit customer' : 'New customer'} footer={<Button title="Save customer" busy={save.busy} disabled={!f.name.trim() || (!!id && !d)} onPress={submit} />}>
      <Field label="Name" value={f.name} onChange={set('name')} autoFocus={!id} />
      <Field label="Phone" value={f.phone} onChange={set('phone')} keyboard="phone-pad" hint="Used to spot customers you already have" />
      <Field label="Email" value={f.email} onChange={set('email')} keyboard="email-address" />
      <Field label="Address" value={f.address} onChange={set('address')} lines={2} hint="Printed on invoices. With GST, a business customer's full address is needed." />
      <Field label="GSTIN" value={f.tax_id} onChange={set('tax_id')} hint="Only for a business customer that is GST-registered" />
      <Field label="Notes" value={f.notes} onChange={set('notes')} lines={2} />
    </Screen>
  );
}
