import * as ImagePicker from 'expo-image-picker';
import { router } from 'expo-router';
import { useState } from 'react';
import { Image, View } from 'react-native';
import { qs, send, useGet, useSave } from '@/lib/api';
import { uploadLogo } from '@/lib/files';
import type { Drawing, Settings } from '@/lib/types';
import { Button, Card, goBack, Item, Load, Row, Screen, Section, T } from '@/ui/base';
import { Chips, Field, useForm } from '@/ui/inputs';
import { ask, attempt } from '@/ui/overlays';
import { LAYOUTS, Paper } from '@/ui/paper';
import { gap } from '@/ui/theme';

const blank: Settings = { business_name: '', address: '', phone: '', email: '', tax_id: '', timezone: 'Asia/Kolkata', week_starts_on: 1, invoice_prefix: 'INV', payment_terms: '', invoice_footer: '', invoice_layout: 'modern', payment_details: '', signatory: '' };

export default function SettingsPage() {
  const q = useGet<Settings>('/settings');
  const { f, set } = useForm(blank, q.data);
  const save = useSave(() => send('PUT', '/settings', f));
  const sample = useGet<Drawing>('/settings/invoice-preview' + qs({ layout: f.invoice_layout }));
  const gst = q.data?.gst_enabled;
  return (
    <Screen title="Company and invoices" footer={<Button title="Save" busy={save.busy} disabled={!q.data || !f.business_name.trim() || !f.invoice_prefix.trim()} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Company details saved')} />}>
      <Load q={q}>
        <Section title="Company">
          <View style={{ gap: gap.l }}>
            <Logo data={sample.data?.logo ?? null} />
            <Field label="Company name" value={f.business_name} onChange={set('business_name')} />
            <Field label="Address" value={f.address} onChange={set('address')} lines={3} placeholder={'Building and street\nTown, district\nKerala - PIN code'} />
            <Field label="Phone" value={f.phone} onChange={set('phone')} keyboard="phone-pad" />
            <Field label="Email" value={f.email} onChange={set('email')} keyboard="email-address" />
          </View>
        </Section>
        <Section title="GST">
          <Card flush><Item icon="calculator-outline" title={gst ? `On, usually ${q.data?.gst_rate}%` : 'Off'} sub={gst ? `GSTIN ${q.data?.tax_id}` : 'Turn on, add your GSTIN and set the rate'} last onPress={() => router.push('/gst')} /></Card>
        </Section>
        <Section title="On every invoice">
          <View style={{ gap: gap.l }}>
            <Field label="Payment details" value={f.payment_details ?? ''} onChange={set('payment_details')} lines={3} placeholder={'Bank, account number, IFSC\nUPI ID'} hint="So customers know where to pay" />
            <Field label="Payment terms" value={f.payment_terms} onChange={set('payment_terms')} lines={2} />
            <Field label="Signed by" value={f.signatory ?? ''} onChange={set('signatory')} hint="Name under the signature line" />
            <Field label="Footer message" value={f.invoice_footer} onChange={set('invoice_footer')} />
            <Field label="Invoice number starts with" value={f.invoice_prefix} onChange={set('invoice_prefix')} hint={`Next numbers look like ${f.invoice_prefix || 'INV'}-2627-0001`} />
          </View>
        </Section>
        <Section title="Usual invoice layout">
          <Chips wrap options={LAYOUTS} value={f.invoice_layout ?? 'modern'} onChange={set('invoice_layout')} />
          <Load q={sample}>{sample.data ? <Paper d={sample.data} label="Sample invoice in this layout" /> : null}</Load>
          <T kind="small" tone="dim">A sample with your saved details. Anyone can pick another layout when viewing or sharing an invoice. New details appear on new invoices and new versions only.</T>
        </Section>
        <Section title="Reports">
          <View style={{ gap: gap.l }}>
            <View style={{ gap: gap.s }}><T kind="small" tone="dim">Week starts on</T><Chips options={[['1', 'Monday'], ['0', 'Sunday'], ['6', 'Saturday']]} value={String(f.week_starts_on) as never} onChange={(v) => set('week_starts_on')(Number(v))} /></View>
            <Field label="Timezone" value={f.timezone} onChange={set('timezone')} hint="Decides when a day, week or month begins, e.g. Asia/Kolkata" />
          </View>
        </Section>
      </Load>
    </Screen>
  );
}

function Logo({ data }: { data: string | null }) {
  const put = useSave(uploadLogo);
  const remove = useSave(() => send('DELETE', '/settings/logo'));
  const [picking, setPicking] = useState(false);
  const pick = async () => {
    setPicking(true);
    await attempt(async () => {
      const a = (await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 1 })).assets?.[0];
      if (a) await put.run(a);
    });
    setPicking(false);
  };
  return (
    <Row style={{ gap: gap.l }}>
      <View style={{ width: 84, height: 84, borderRadius: 14, backgroundColor: '#FFFFFF', alignItems: 'center', justifyContent: 'center', overflow: 'hidden' }}>
        {data ? <Image accessibilityLabel="Company logo" source={{ uri: `data:image/png;base64,${data}` }} style={{ width: 72, height: 72 }} resizeMode="contain" /> : <T kind="small" style={{ color: '#5B6E73' }}>No logo</T>}
      </View>
      <View style={{ flex: 1, gap: gap.s }}>
        <Button kind="quiet" icon="image-outline" title={data ? 'Change logo' : 'Add logo'} busy={picking || put.busy} onPress={() => void pick()} />
        {data ? <Button kind="danger" title="Remove" busy={remove.busy} onPress={() => void (async () => { if ((await ask({ title: 'Remove the logo?', confirm: 'Remove', danger: true })) !== null) await attempt(() => remove.run(), 'Logo removed'); })()} /> : null}
      </View>
    </Row>
  );
}
