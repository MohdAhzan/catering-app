import { useMemo } from 'react';
import { View } from 'react-native';
import { send, useGet, useSave } from '@/lib/api';
import type { Settings } from '@/lib/types';
import { Button, Card, goBack, Load, Screen, Section, T } from '@/ui/base';
import { Field, NumberField, Segments, Toggle, useForm } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { gap } from '@/ui/theme';

const blank = { enabled: false, gstin: '', rate: '5', inclusive: false, sac: '996334' };

export default function GSTPage() {
  const q = useGet<Settings>('/settings');
  const d = q.data;
  const loaded = useMemo(() => d && { enabled: !!d.gst_enabled, gstin: d.tax_id, rate: d.gst_rate ?? '5', inclusive: !!d.gst_inclusive, sac: d.gst_sac ?? '996334' }, [d]);
  const { f, set } = useForm(blank, loaded);
  const save = useSave(() => send('PUT', '/settings/gst', { ...f, rate: f.rate || '0' }));
  return (
    <Screen title="GST" footer={<Button title="Save" busy={save.busy} disabled={!d || (f.enabled && !f.gstin.trim())} onPress={() => void attempt(async () => { await save.run(); goBack(); }, f.enabled ? 'GST is on for new events' : 'GST is off for new events')} />}>
      <Load q={q}>
        <Card>
          <Toggle label="Charge GST" value={f.enabled} onChange={set('enabled')} hint="Only turn this on if the business is registered for GST" />
          <T kind="small" tone="dim">This applies to new events. Events you already have stay as they are; open one and tap edit to change it.</T>
        </Card>
        {f.enabled ? <>
          <Field label="GSTIN" value={f.gstin} onChange={(v) => set('gstin')(v.toUpperCase())} hint="15 characters, from your registration certificate" />
          <Section title="Usual rate and prices">
            <View style={{ gap: gap.l }}>
              <NumberField label="GST rate %" value={f.rate} onChange={set('rate')} money={false} hint="Outdoor catering is commonly 5%. Ask your accountant which rate applies to you." />
              <View style={{ gap: gap.s }}>
                <Segments options={[['add', 'Add GST on top'], ['in', 'Price includes GST']]} value={f.inclusive ? 'in' : 'add'} onChange={(v) => set('inclusive')(v === 'in')} />
                <T kind="small" tone="dim">{f.inclusive ? 'If you quote ₹10,000, the customer pays ₹10,000 and GST comes out of it.' : 'If you quote ₹10,000, the customer pays ₹10,000 plus GST.'}</T>
              </View>
              <Field label="SAC code" value={f.sac} onChange={set('sac')} keyboard="number-pad" hint="996334 is outdoor catering" />
            </View>
          </Section>
          <T kind="small" tone="dim">You can change the rate, the price type or the state on any single event. GST is kept apart from revenue and profit. When you pay it to the government, record it under “GST paid to government” in business expenses.</T>
        </> : null}
      </Load>
    </Screen>
  );
}
