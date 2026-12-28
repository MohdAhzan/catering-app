import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { useGet } from '@/lib/api';
import { openFile } from '@/lib/files';
import { day, isZero, range } from '@/lib/format';
import { periodQuery, usePeriod } from '@/lib/period';
import type { Report } from '@/lib/types';
import { Amount, Badge, Button, Card, Empty, Item, Line, LinkText, Load, Row, Screen, Section, T } from '@/ui/base';
import { Donut, TrendChart } from '@/ui/charts';
import { Segments, Toggle } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { Bell, Compared, PeriodButton, useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

export default function Reports() {
  const can = useCan();
  const p = usePeriod();
  const query = periodQuery(p);
  const q = useGet<Report>('/reports/financial' + query);
  const r = q.data;
  const [busy, setBusy] = useState('');
  const [sort, setSort] = useState<'date' | 'best' | 'cost'>('date');
  const [all, setAll] = useState(false);
  const save = async (ext: 'pdf' | 'csv') => {
    setBusy(ext);
    await attempt(() => openFile(`/reports/financial/${ext}${query}`, `report-${r?.from}-to-${r?.to}.${ext}`));
    setBusy('');
  };
  const cash = r?.basis === 'transaction';
  const events = [...(r?.events ?? [])].sort((a, b) => (sort === 'best' ? Number(b.profit) - Number(a.profit) : sort === 'cost' ? Number(b.expenses) - Number(a.expenses) : 0));
  const shown = all ? events : events.slice(0, 6);
  return (
    <Screen tab title="Reports" right={<Bell />}
      footer={can('reports.export') && r ? <Row><Button kind="quiet" icon="document-outline" title="PDF" busy={busy === 'pdf'} onPress={() => void save('pdf')} style={{ flex: 1 }} /><Button kind="quiet" icon="grid-outline" title="Excel (CSV)" busy={busy === 'csv'} onPress={() => void save('csv')} style={{ flex: 1 }} /></Row> : undefined}>
      <View style={{ gap: gap.m }}>
        <PeriodButton from={r?.from} to={r?.to} />
        <Segments options={[['event', 'Profit by event date'], ['transaction', 'Cash by payment date']]} value={p.basis} onChange={(basis) => usePeriod.setState({ basis })} />
        <T kind="small" tone="dim">{p.basis === 'event' ? 'What events in this period earned and cost, even if money moved in another month.' : 'Money that actually came in or went out in this period, whichever event it was for.'}</T>
        {p.basis === 'event' ? <Toggle label="Include upcoming events" hint="Adds estimates for events not completed yet" value={p.upcoming} onChange={(upcoming) => usePeriod.setState({ upcoming })} /> : null}
      </View>
      <Load q={q}>
        {r ? <>
          <Card>
            <Line k={r.labels.income}><Amount v={r.totals.income} /></Line>
            <Line k="Event expenses"><Amount v={r.totals.event_expenses} /></Line>
            {cash ? null : <Line k="Gross profit" strong><Amount v={r.totals.gross_profit} signed /></Line>}
            <Line k="Business expenses"><Amount v={r.totals.business_expenses} /></Line>
            <Line k={r.labels.net + (r.include_upcoming ? ' (estimated)' : '')} strong><Amount v={r.totals.net} kind="title" signed /></Line>
            {r.totals.margin && !cash ? <Line k="Profit margin">{r.totals.margin + '%'}</Line> : null}
            <Compared before={r.previous} label={range(r.previous_from, r.previous_to)} />
          </Card>
          {r.trend.length > 1 ? <Section title="Over this period"><Card><TrendChart choose data={r.trend} labels={r.labels} /></Card></Section> : null}
          <Card flush><Item icon="bar-chart-outline" title="Price and profit" sub="Per guest, item, customer and type of event" last onPress={() => router.push('/insights')} /></Card>
          <Section title={cash ? 'Money out, by category' : 'Expenses by category'} action={r.expense_categories.length ? <LinkText onPress={() => router.push('/report-expenses')}>See all</LinkText> : undefined}>
            <Card>{r.expense_categories.length ? <Donut rows={r.expense_categories} total={r.totals.total_expenses} label={r.labels.expenses} onPress={(n) => router.push(`/report-expenses?category=${encodeURIComponent(n)}`)} /> : <Empty icon="receipt-outline" title="No expenses in this period" />}</Card>
          </Section>
          <Section title="Payments received">
            <Card>
              <Line k="Advances"><Amount v={r.payments.advances} /></Line>
              <Line k="Other payments"><Amount v={r.payments.payments} /></Line>
              {isZero(r.payments.refunds) ? null : <Line k="Refunds given"><Amount v={'-' + r.payments.refunds} /></Line>}
              <Line k="Total collected" strong><Amount v={r.payments.collected} /></Line>
              <Line k="Still owed for events in this period"><Amount v={r.events_outstanding} tone={isZero(r.events_outstanding) ? 'text' : 'warn'} /></Line>
              {isZero(r.refunds_due) ? null : <Line k="Refunds to give customers"><Amount v={r.refunds_due} tone="bad" /></Line>}
              <Line k="Bills not paid yet"><Amount v={r.unpaid_expenses} tone={isZero(r.unpaid_expenses) ? 'text' : 'warn'} /></Line>
              {cash ? null : <><Line k="Additional charges"><Amount v={r.additional_charges} /></Line><Line k="Discounts given"><Amount v={r.discounts} /></Line></>}
            </Card>
          </Section>
          {r.gst ? (
            <Section title="GST on issued invoices">
              <Card>
                <Line k="Taxable value"><Amount v={r.gst.taxable} /></Line>
                {isZero(r.gst.cgst) ? null : <><Line k="CGST"><Amount v={r.gst.cgst} /></Line><Line k="SGST"><Amount v={r.gst.sgst} /></Line></>}
                {isZero(r.gst.igst) ? null : <Line k="IGST"><Amount v={r.gst.igst} /></Line>}
                <Line k="Total GST" strong><Amount v={r.gst.gst} /></Line>
                {r.gst.not_invoiced ? <T kind="small" tone="warn">{r.gst.not_invoiced === 1 ? '1 finished GST event has' : `${r.gst.not_invoiced} finished GST events have`} no issued invoice yet, so {r.gst.not_invoiced === 1 ? 'it is' : 'they are'} not in this figure.</T> : null}
                <T kind="small" tone="dim">{cash ? 'Money in includes GST collected from customers.' : 'By invoice date. GST is not part of revenue or profit.'} The Excel file lists every invoice for your accountant.</T>
              </Card>
            </Section>
          ) : null}
          <Section title="Events">
            <Card>
              {([['Total', 'total'], ['Enquiries', 'enquiries'], ['Confirmed', 'confirmed'], ['In progress', 'in_progress'], ['Completed', 'completed'], ['Cancelled', 'cancelled'], ['Made a profit', 'profitable'], ['Made a loss', 'loss_making'], ['Fully paid', 'fully_paid'], ['Partly paid', 'partially_paid'], ['Unpaid', 'unpaid']] as const)
                .filter(([, k]) => k === 'total' || r.counts[k]).map(([n, k]) => <Line key={k} k={n}>{String(r.counts[k])}</Line>)}
            </Card>
          </Section>
          {events.length ? (
            <Section title="Event by event" action={events.length > 6 ? <LinkText onPress={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${events.length}`}</LinkText> : undefined}>
              <Segments options={[['date', 'By date'], ['best', 'Most profit'], ['cost', 'Most expense']]} value={sort} onChange={setSort} />
              <Card flush>
                {shown.map((e, i) => (
                  <Item key={e.id} title={e.name} last={i === shown.length - 1} onPress={() => router.push(`/event/${e.id}`)}
                    sub={<Row wrap><T kind="small" tone="dim">{day(e.date)}</T><Badge v={e.status} />{!cash && !e.counted ? <T kind="small" tone="dim">not in totals</T> : null}</Row>}
                    right={<View style={{ alignItems: 'flex-end' }}><Amount v={e.profit} signed /><T kind="small" tone="dim">{sort === 'cost' ? 'cost ' : e.is_actual ? 'profit' : 'estimate'}{sort === 'cost' ? <Amount v={e.expenses} kind="small" tone="dim" /> : null}</T></View>} />
                ))}
              </Card>
            </Section>
          ) : null}
        </> : null}
      </Load>
    </Screen>
  );
}
