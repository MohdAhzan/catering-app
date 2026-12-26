import { router, useLocalSearchParams } from 'expo-router';
import { Linking } from 'react-native';
import { useGet } from '@/lib/api';
import { day, isNeg, isZero, label } from '@/lib/format';
import type { CustomerDetail } from '@/lib/types';
import { Amount, Button, Card, Empty, IconButton, Item, Line, Load, Row, Screen, Section, T } from '@/ui/base';
import { toast } from '@/ui/overlays';
import { EventRow, useCan } from '@/ui/shared';

export default function CustomerPage() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const can = useCan();
  const q = useGet<CustomerDetail>(`/customers/${id}`);
  const x = q.data;
  const open = (url: string) => void Linking.openURL(url).catch(() => toast("This device can't open that", true));
  return (
    <Screen title={x?.name ?? 'Customer'} right={can('customers.manage') ? <IconButton icon="create-outline" name="Edit customer" onPress={() => router.push(`/customer-form?id=${id}`)} /> : null}
      footer={can('events.create') ? <Button kind="action" icon="add" title="New event for this customer" onPress={() => router.push(`/event-form?customerId=${id}`)} /> : undefined}>
      <Load q={q}>
        {x ? <>
          <Card>
            {x.phone || x.email ? <Row>{x.phone ? <Button kind="quiet" icon="call-outline" title={x.phone} onPress={() => open(`tel:${x.phone}`)} style={{ flex: 1 }} /> : null}{x.email ? <Button kind="quiet" icon="mail-outline" title="Email" onPress={() => open(`mailto:${x.email}`)} /> : null}</Row> : null}
            {x.address ? <T>{x.address}</T> : null}
            {x.notes ? <T tone="dim">{x.notes}</T> : null}
            {x.total_billed !== undefined ? <><Line k="Business so far"><Amount v={x.total_billed} /></Line><Line k="Owes now" strong><Amount v={x.outstanding} kind="head" tone={isZero(x.outstanding) ? 'good' : 'warn'} /></Line></> : null}
          </Card>
          <Section title="Events"><Card flush>{x.events.length ? x.events.map((e, i) => <EventRow key={e.id} e={e} last={i === x.events.length - 1} />) : <Empty icon="calendar-outline" title="No events yet" />}</Card></Section>
          {x.payments?.length ? <Section title="Payments"><Card flush>{x.payments.map((p, i) => <Item key={p.id} title={p.event_name} dim={!!p.reversed_by_id || p.kind === 'reversal'} last={i === x.payments!.length - 1} sub={`${day(p.payment_date)} · ${p.kind === 'reversal' ? 'Correction' : label(p.kind)} · ${label(p.method)}`} right={<Amount v={p.signed} tone={isNeg(p.signed) ? 'bad' : 'text'} />} onPress={() => router.push(`/event/${p.event_id}?tab=payments`)} />)}</Card></Section> : null}
        </> : null}
      </Load>
    </Screen>
  );
}
