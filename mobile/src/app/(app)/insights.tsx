import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { qs, useGet } from '@/lib/api';
import { inr } from '@/lib/format';
import { periodQuery, usePeriod } from '@/lib/period';
import type { Insights as Data } from '@/lib/types';
import { Amount, Card, Empty, Item, LinkText, Load, Row, Screen, Section, T } from '@/ui/base';
import { Donut, PartBars, PriceCost, ProfitChart, TrendChart } from '@/ui/charts';
import { PeriodButton, useCan } from '@/ui/shared';
import { gap } from '@/ui/theme';

const FEW = 5;

export default function Insights() {
  const p = usePeriod();
  const can = useCan();
  const q = useGet<Data>('/reports/insights' + periodQuery({ ...p, basis: 'event' }));
  const d = q.data;
  const r = d?.report;
  return (
    <Screen title="Price and profit">
      <PeriodButton from={r?.from} to={r?.to} />
      <Load q={q}>
        {d && r ? <>
          <Section title={r.trend.length > 1 ? 'Over this period' : 'Last 6 months'}><Card><TrendChart choose data={r.trend.length > 1 ? r.trend : r.monthly_trend} labels={r.labels} /></Card></Section>
          <Section title="Profit by month"><Card><ProfitChart data={r.monthly_trend} /></Card></Section>
          {!d.types.length ? <Card><Empty icon="bar-chart-outline" title="No finished events in this period" body="Choose a longer period, or mark events completed, to compare prices and profit." /></Card> : null}
          {d.average ? (
            <Section title="Per guest">
              <Row style={{ gap: gap.m, alignItems: 'stretch' }}>
                {([['Price', d.average.price, false], ['Cost', d.average.cost, false], ['Profit', d.average.profit, true]] as const).map(([k, v, signed]) => <Card key={k} style={{ flex: 1, gap: 2, paddingHorizontal: gap.m }}><T kind="small" tone="dim">{k}</T><Amount v={v} signed={signed} /></Card>)}
              </Row>
              <More rows={d.per_guest}>{(rows) => <PriceCost rows={rows} onPress={(x) => router.push(`/event/${x.id}`)} />}</More>
              <T kind="small" tone="dim">Counts events with a number of guests. Rent, salaries and other business expenses are not part of the cost.</T>
            </Section>
          ) : null}
          {d.types.length ? <Section title="Profit by type of event"><More rows={d.types}>{(rows) => <PartBars rows={rows} />}</More></Section> : null}
          {d.customers.length ? <Section title="Profit by customer"><More rows={d.customers}>{(rows) => <PartBars rows={rows} />}</More></Section> : null}
          {r.expense_categories.length ? (
            <Section title="Where the money went"><Card><Donut rows={r.expense_categories} total={r.totals.total_expenses} label="Expenses" onPress={(n) => router.push(`/report-expenses?category=${encodeURIComponent(n)}`)} /></Card></Section>
          ) : null}
          {d.items.length ? (
            <Section title="Item prices">
              <More flush rows={d.items}>{(rows) => rows.map((x, i) => (
                <Item key={x.id} title={x.name} last={i === rows.length - 1}
                  onPress={can('items.update') ? () => router.push(`/item-form${qs({ id: x.id, name: x.name })}` as never) : undefined}
                  sub={<View>
                    <T kind="small" tone="dim" num>{x.quantity} {x.unit} in {x.events === 1 ? '1 event' : `${x.events} events`} · {inr(x.revenue)}</T>
                    <T kind="small" tone="dim" num>{x.lowest === x.highest ? `Always charged ${inr(x.lowest)}` : `Charged ${inr(x.lowest)} to ${inr(x.highest)}`} · catalog {inr(x.price)}</T>
                    {x.cost && x.margin ? <T kind="small" tone={x.margin.startsWith('-') ? 'bad' : 'good'} num>{x.margin}% margin over a cost of {inr(x.cost)}</T> : null}
                  </View>}
                  right={<View style={{ alignItems: 'flex-end' }}><Amount v={x.average} /><T kind="small" tone="dim">average</T></View>} />))}</More>
              <T kind="small" tone="dim">From events priced by their items. Add a cost price to an item in the catalog to see its margin.</T>
            </Section>
          ) : null}
        </> : null}
      </Load>
    </Screen>
  );
}

/** The first few, with a link to see the rest. */
function More<X>({ rows, children, flush }: { rows: X[]; children: (rows: X[]) => React.ReactNode; flush?: boolean }) {
  const [all, setAll] = useState(false);
  return (
    <>
      <Card flush={flush}>{children(all ? rows : rows.slice(0, FEW))}</Card>
      {rows.length > FEW ? <View style={{ alignSelf: 'flex-start' }}><LinkText onPress={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${rows.length}`}</LinkText></View> : null}
    </>
  );
}
