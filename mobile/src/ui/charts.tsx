import { Pressable, View } from 'react-native';
import { inr, inrShort, isNeg } from '@/lib/format';
import type { TrendPoint } from '@/lib/types';
import { Amount, Row, T } from './base';
import { gap, useTheme } from './theme';
import { useState } from 'react';

// Bar heights are the only place amounts become numbers: a pixel can't show paise.
const px = (v: string, max: number, h: number) => (max > 0 ? Math.max((Math.abs(Number(v)) / max) * h, Number(v) ? 2 : 0) : 0);

/** Income beside expenses for each period; tap a period to read its figures. */
export function TrendChart({ data, labels, height = 130 }: { data: TrendPoint[]; labels: { income: string; expenses: string; net: string }; height?: number }) {
  const { c } = useTheme();
  const [at, setAt] = useState<number | null>(null);
  const max = Math.max(...data.flatMap((d) => [Math.abs(Number(d.income)), Number(d.expenses)]), 0);
  // Opens on the latest period that has anything in it, not an empty future one.
  const latest = data.findLastIndex((d) => Number(d.income) || Number(d.expenses));
  const pick = data[at ?? (latest < 0 ? data.length - 1 : latest)];
  if (!pick) return null;
  return (
    <View style={{ gap: gap.m }}>
      <Row style={{ alignItems: 'flex-end', height: height + 24, gap: data.length > 8 ? 2 : 6 }}>
        {data.map((d, i) => (
          <Pressable key={d.from} accessibilityRole="button" accessibilityLabel={`${d.label}: ${labels.income} ${inr(d.income)}, ${labels.expenses} ${inr(d.expenses)}, ${labels.net} ${inr(d.net)}`}
            onPress={() => setAt(i)} style={{ flex: 1, alignItems: 'center', justifyContent: 'flex-end', height: '100%', borderRadius: 8, backgroundColor: d === pick ? c.sunken : 'transparent' }}>
            <Row style={{ alignItems: 'flex-end', gap: 2 }}>
              <View style={{ width: data.length > 8 ? 7 : 14, height: px(d.income, max, height), backgroundColor: c.brand, borderTopLeftRadius: 3, borderTopRightRadius: 3 }} />
              <View style={{ width: data.length > 8 ? 7 : 14, height: px(d.expenses, max, height), backgroundColor: c.action, borderTopLeftRadius: 3, borderTopRightRadius: 3 }} />
            </Row>
            <T kind="small" tone={d === pick ? 'text' : 'dim'} lines={1} style={{ fontSize: 11, lineHeight: 22 }}>{data.length > 8 ? d.label.slice(0, 1) : d.label}</T>
          </Pressable>
        ))}
      </Row>
      <Row wrap style={{ justifyContent: 'space-between' }}>
        <Key color={c.brand} name={labels.income} v={pick.income} />
        <Key color={c.action} name={labels.expenses} v={pick.expenses} />
        <View><T kind="small" tone="dim">{pick.label} {labels.net.toLowerCase()}</T><Amount v={pick.net} signed /></View>
      </Row>
    </View>
  );
}
const Key = ({ color, name, v }: { color: string; name: string; v: string }) => (
  <View><Row style={{ gap: 5 }}><View style={{ width: 9, height: 9, borderRadius: 2, backgroundColor: color }} /><T kind="small" tone="dim">{name}</T></Row><Amount v={v} /></View>
);

/** Profit above the line, loss below it. */
export function ProfitChart({ data, height = 110 }: { data: TrendPoint[]; height?: number }) {
  const { c } = useTheme();
  const up = Math.max(...data.map((d) => Number(d.net)), 0);
  const down = Math.max(...data.map((d) => -Number(d.net)), 0);
  const span = up + down || 1;
  return (
    <Row style={{ gap: 6 }}>
      {data.map((d) => (
        <View key={d.from} accessible accessibilityLabel={`${d.label}: ${inr(d.net)}`} style={{ flex: 1, alignItems: 'center' }}>
          <View style={{ height: (up / span) * height + 18, justifyContent: 'flex-end', alignItems: 'center' }}>
            {!isNeg(d.net) ? <><T kind="small" tone="dim" lines={1} style={{ fontSize: 10.5 }}>{inrShort(d.net)}</T><View style={{ width: 24, height: px(d.net, span, height), backgroundColor: c.good, borderTopLeftRadius: 3, borderTopRightRadius: 3 }} /></> : null}
          </View>
          <View style={{ height: 1, alignSelf: 'stretch', backgroundColor: c.dim }} />
          <View style={{ height: (down / span) * height + (down ? 18 : 0), alignItems: 'center' }}>
            {isNeg(d.net) ? <><View style={{ width: 24, height: px(d.net, span, height), backgroundColor: c.bad, borderBottomLeftRadius: 3, borderBottomRightRadius: 3 }} /><T kind="small" tone="dim" lines={1} style={{ fontSize: 10.5 }}>{inrShort(d.net)}</T></> : null}
          </View>
          <T kind="small" tone="dim" style={{ fontSize: 11 }}>{d.label}</T>
        </View>
      ))}
    </Row>
  );
}

/** Shares of a whole as labelled bars; easier to compare than pie slices. */
export function Shares({ rows, onPress }: { rows: { name: string; amount: string; share: string }[]; onPress?: (name: string) => void }) {
  const { c } = useTheme();
  const max = Math.max(...rows.map((r) => Number(r.share)), 0.1);
  return (
    <View style={{ gap: gap.m }}>
      {rows.map((r) => (
        <Pressable key={r.name} disabled={!onPress} accessibilityRole={onPress ? 'button' : undefined} onPress={() => onPress?.(r.name)} style={{ gap: 5, minHeight: 40, justifyContent: 'center' }}>
          <Row style={{ justifyContent: 'space-between' }}>
            <T lines={1} style={{ flexShrink: 1 }}>{r.name}</T>
            <Row><T kind="small" tone="dim" num>{r.share}%</T><Amount v={r.amount} /></Row>
          </Row>
          <View style={{ height: 6, borderRadius: 3, backgroundColor: c.sunken }}><View style={{ height: 6, borderRadius: 3, backgroundColor: c.brand, width: `${(Number(r.share) / max) * 100}%` }} /></View>
        </Pressable>
      ))}
    </View>
  );
}
