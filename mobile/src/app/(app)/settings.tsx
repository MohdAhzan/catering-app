import { View } from 'react-native';
import { send, useGet, useSave } from '@/lib/api';
import type { Settings } from '@/lib/types';
import { Button, goBack, Load, Screen, Section, T } from '@/ui/base';
import { Chips, Field, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { gap } from '@/ui/theme';

const blank: Settings = { business_name: '', address: '', phone: '', email: '', tax_id: '', timezone: 'Asia/Kolkata', week_starts_on: 1, invoice_prefix: 'INV', payment_terms: '', invoice_footer: '' };

export default function SettingsPage() {
  const q = useGet<Settings>('/settings');
  const { f, set } = useForm(blank, q.data);
  const save = useSave(() => send('PUT', '/settings', f));
  return (
    <Screen title="Business settings" footer={<Button title="Save settings" busy={save.busy} disabled={!q.data || !f.business_name.trim() || !f.invoice_prefix.trim()} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Settings saved')} />}>
      <Load q={q}>
        <Section title="Printed on invoices">
          <View style={{ gap: gap.l }}>
            <Field label="Business name" value={f.business_name} onChange={set('business_name')} />
            <Field label="Address" value={f.address} onChange={set('address')} lines={2} />
            <Field label="Phone" value={f.phone} onChange={set('phone')} keyboard="phone-pad" />
            <Field label="Email" value={f.email} onChange={set('email')} keyboard="email-address" />
            <Field label="Tax ID / GSTIN" value={f.tax_id} onChange={set('tax_id')} />
            <Field label="Invoice number starts with" value={f.invoice_prefix} onChange={set('invoice_prefix')} hint={`Next numbers look like ${f.invoice_prefix || 'INV'}-2627-0001`} />
            <Field label="Payment terms" value={f.payment_terms} onChange={set('payment_terms')} lines={2} />
            <Field label="Footer message" value={f.invoice_footer} onChange={set('invoice_footer')} />
            <T kind="small" tone="dim">Changes appear on new invoices and new versions only.</T>
          </View>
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
