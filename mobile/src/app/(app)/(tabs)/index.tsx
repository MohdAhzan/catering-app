import { router } from 'expo-router';
import { View } from 'react-native';
import { quickActions, useAllowed } from '@/features';
import { useGet, useSession } from '@/lib/api';
import { inr, isZero, range } from '@/lib/format';
import { periodQuery, usePeriod } from '@/lib/period';
import type { EventView, List, Report } from '@/lib/types';
import { Amount, Button, Card, Empty, Icon, Item, LinkText, Load, Row, Screen, Section, T } from '@/ui/base';
import { Donut, ProfitChart, TrendChart } from '@/ui/charts';
import { Bell, Compared, EventRow, PeriodButton } from '@/ui/shared';
import { gap, useTheme } from '@/ui/theme';

export default function Home() {
  const { user, can } = useSession();
  const money = can('reports.view', 'events.view_all', 'events.view_financials');
  return (
    <Screen tab title={`Hello, ${user?.name.split(' ')[0]}`} right={<Bell />}>
      {money ? <Money /> : null}
      <Upcoming />
      {money ? null : <Shortcuts />}
    </Screen>
  );
}

function Money() {
  const { c } = useTheme();
  const period = usePeriod();
  const q = useGet<Report>('/reports/financial' + periodQuery(period));
  const r = q.data;
  const waiting = r?.counts.needs_completion ?? 0;
  return (
    <View style={{ gap: gap.l }}>
      <PeriodButton from={r?.from} to={r?.to} />
      <Load q={q}>
        {r ? <>
          <Card onPress={() => router.push('/reports')} style={{ gap: gap.l }}>
            <View style={{ gap: 2 }}>
              <T tone="dim">{r.labels.net}{r.include_upcoming ? ' (estimated)' : ''}</T>
              <Amount v={r.totals.net} kind="hero" signed />
              <Compared before={r.previous} label={range(r.previous_from, r.previous_to)} />
            </View>
            <Row style={{ alignItems: 'flex-start', gap: gap.l }}>
              <Fig k={r.labels.income} v={r.totals.income} />
              <Fig k={r.labels.expenses} v={r.totals.total_expenses} />
              {r.totals.margin && r.basis === 'event' ? <View style={{ flex: 0.7 }}><T kind="small" tone="dim">Margin</T><T kind="strong" num>{r.totals.margin}%</T></View> : null}
            </Row>
            {r.estimate && !r.include_upcoming && r.counts.upcoming ? (
              <View style={{ borderTopWidth: 1, borderColor: c.line, paddingTop: gap.m }}>
                <T kind="small" tone="dim">With {r.counts.upcoming} upcoming {r.counts.upcoming === 1 ? 'event' : 'events'}, expected {inr(r.estimate.net)}</T>
              </View>
            ) : null}
          </Card>
          {waiting ? (
            <Card onPress={() => router.push(`/events?when=past&at=${Date.now()}`)} style={{ backgroundColor: c.warnSoft, borderColor: c.warnSoft, flexDirection: 'row', alignItems: 'center' }}>
              <Icon name="alert-circle-outline" color={c.warn} />
              <T style={{ flex: 1 }} tone="warn">{waiting === 1 ? '1 past event is' : `${waiting} past events are`} not marked completed, so {waiting === 1 ? "it isn't" : "they aren't"} counted in profit yet.</T>
            </Card>
          ) : null}
          <Row style={{ gap: gap.m, alignItems: 'stretch' }}>
            <Card style={{ flex: 1, gap: 2 }}><T kind="small" tone="dim">Collected</T><Amount v={r.payments.collected} kind="head" /><T kind="small" tone="dim">in this period</T></Card>
            <Card style={{ flex: 1, gap: 2 }}><T kind="small" tone="dim">Customers owe</T><Amount v={r.receivable_now} kind="head" tone={isZero(r.receivable_now) ? 'text' : 'warn'} /><T kind="small" tone="dim">today, all events</T></Card>
          </Row>
          <Row style={{ gap: gap.m, alignItems: 'stretch' }}>
            {([['Events', r.counts.total], ['Completed', r.counts.completed], ['Upcoming', r.counts.upcoming]] as const).map(([k, v]) => (
              <Card key={k} style={{ flex: 1, gap: 2, paddingHorizontal: gap.m }}><T kind="small" tone="dim" lines={1}>{k}</T><T kind="head" num>{v}</T></Card>
            ))}
          </Row>
          <Section title="Last 6 months" action={<LinkText onPress={() => router.push('/insights')}>Price and profit</LinkText>}><Card><TrendChart choose data={r.monthly_trend} labels={r.labels} /></Card></Section>
          <Section title={r.basis === 'event' ? 'Profit by month' : 'Cash flow by month'}><Card><ProfitChart data={r.monthly_trend} /></Card></Section>
          {r.expense_categories.length ? (
            <Section title="Where the money went" action={<LinkText onPress={() => router.push('/reports')}>Full report</LinkText>}>
              <Card><Donut rows={r.expense_categories} total={r.totals.total_expenses} label={r.labels.expenses} onPress={(name) => router.push(`/report-expenses?category=${encodeURIComponent(name)}`)} /></Card>
            </Section>
          ) : null}
        </> : null}
      </Load>
    </View>
  );
}
const Fig = ({ k, v }: { k: string; v: string }) => <View style={{ flex: 1 }}><T kind="small" tone="dim">{k}</T><Amount v={v} /></View>;

function Upcoming() {
  const q = useGet<List<EventView>>('/events?when=upcoming&sort=date&status=inquiry,quotation_pending,confirmed,in_progress&limit=5');
  const rows = q.data?.data ?? [];
  return (
    <Section title="Coming up" action={<LinkText onPress={() => router.push('/events')}>All events</LinkText>}>
      <Card flush><Load q={q}>{rows.length ? rows.map((e, i) => <EventRow key={e.id} e={e} last={i === rows.length - 1} />) : <Empty icon="calendar-outline" title="No upcoming events" />}</Load></Card>
    </Section>
  );
}

function Shortcuts() {
  const actions = useAllowed()(quickActions);
  if (!actions.length) return null;
  return (
    <Section title="Quick add">
      {actions.length === 1 ? <Button kind="action" icon={actions[0]!.icon} title={`Add ${actions[0]!.title.toLowerCase()}`} onPress={() => router.push(actions[0]!.href as never)} />
        : <Card flush>{actions.map((a, i) => <Item key={a.href} icon={a.icon} title={a.title} last={i === actions.length - 1} onPress={() => router.push(a.href as never)} />)}</Card>}
    </Section>
  );
}
