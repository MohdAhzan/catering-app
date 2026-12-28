import { useState, type ReactNode } from 'react';
import { Platform, Pressable, View } from 'react-native';
import Svg, { Circle, Defs, G, Line as Stroke, LinearGradient, Path, Rect, Stop, Text as SvgText, type TextProps } from 'react-native-svg';
import { inr, inrShort, isNeg } from '@/lib/format';
import type { EventPart, PerGuest, TrendPoint } from '@/lib/types';
import { Amount, Row, T } from './base';
import { Segments } from './inputs';
import { CHART_STYLES, gap, setChartLook, useChartColors, useChartLook, useTheme } from './theme';

// Heights and widths are the only place amounts become numbers: a pixel can't
// show paise. Every figure that is written out is the server's own text.

// Without this a browser falls back to a serif face; phones use their own.
const Label = (p: TextProps) => <SvgText fontFamily={Platform.OS === 'web' ? 'system-ui, sans-serif' : undefined} {...p} />;

/** Round steps for an axis covering lo..hi. */
function ticks(lo: number, hi: number, want = 3): number[] {
  const raw = (hi - lo || 1) / want;
  const p = 10 ** Math.floor(Math.log10(raw));
  const step = p * ([1, 2, 5, 10].find((m) => m * p >= raw) ?? 10);
  const out: number[] = [];
  for (let v = Math.floor(lo / step) * step; v < hi + step * 0.999; v += step) out.push(v);
  return out;
}

/** A bar with its far end rounded and its base square on the zero line. */
function bar(x: number, w: number, zero: number, y: number): string {
  const r = Math.min(4, w / 2, Math.abs(zero - y));
  const s = y < zero ? 1 : -1; // up or down
  return `M${x},${zero}V${y + s * r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + s * r}V${zero}Z`;
}

function Sized({ height, children }: { height: number; children: (w: number) => ReactNode }) {
  const [w, setW] = useState(0);
  return <View onLayout={(e) => setW(e.nativeEvent.layout.width)} style={{ height }}>{w ? children(w) : null}</View>;
}

const AXIS = 40, TOP = 8, FOOT = 22;

/** Money in beside money out for each period, as bars, lines or areas. Tap a period to read its figures. */
export function TrendChart({ data, labels, height = 190, choose }: { data: TrendPoint[]; labels: { income: string; expenses: string; net: string }; height?: number; choose?: boolean }) {
  const { c } = useTheme();
  const [first, second] = useChartColors() as [string, string];
  const style = useChartLook((s) => s.style);
  const [at, setAt] = useState<number | null>(null);
  // Opens on the latest period that has anything in it, not an empty future one.
  const latest = data.findLastIndex((d) => Number(d.income) || Number(d.expenses));
  const index = Math.min(at ?? (latest < 0 ? data.length - 1 : latest), data.length - 1);
  const pick = data[index];
  if (!pick) return null;
  const all = data.flatMap((d) => [Number(d.income), Number(d.expenses)]);
  const marks = ticks(Math.min(0, ...all), Math.max(1, ...all));
  const lo = marks[0]!, hi = marks[marks.length - 1]!;
  const shape = data.length < 2 ? 'bars' : style;
  return (
    <View style={{ gap: gap.m }}>
      {choose ? <Segments options={CHART_STYLES} value={style} onChange={(v) => setChartLook({ style: v })} /> : null}
      <Sized height={height}>{(w) => {
        const plot = height - TOP - FOOT;
        const slot = (w - AXIS) / data.length;
        const mid = (i: number) => AXIS + slot * (i + 0.5);
        const y = (v: number) => TOP + ((hi - v) / (hi - lo)) * plot;
        const bw = Math.max(3, Math.min(18, (slot - 8) / 2));
        const every = Math.ceil(30 / slot); // labels that would touch are skipped
        const path = (k: 'income' | 'expenses') => data.map((d, i) => `${i ? 'L' : 'M'}${mid(i)},${y(Number(d[k]))}`).join('');
        return <>
          <Svg width={w} height={height} accessible={false}>
            <Defs>
              {[first, second].map((color, i) => <LinearGradient key={i} id={`fade${i}`} x1="0" y1="0" x2="0" y2="1"><Stop offset="0" stopColor={color} stopOpacity={0.28} /><Stop offset="1" stopColor={color} stopOpacity={0.02} /></LinearGradient>)}
            </Defs>
            <Rect x={mid(index) - slot / 2 + 1} y={0} width={slot - 2} height={height} rx={8} fill={c.sunken} opacity={0.7} />
            {marks.map((v) => <G key={v}>
              <Stroke x1={AXIS} x2={w} y1={y(v)} y2={y(v)} stroke={v === 0 ? c.off : c.line} strokeWidth={1} />
              <Label x={AXIS - 6} y={y(v) + 3.5} fontSize={10.5} fill={c.dim} textAnchor="end">{inrShort(String(v))}</Label>
            </G>)}
            {shape === 'bars' ? data.map((d, i) => <G key={d.from}>
              {Number(d.income) ? <Path d={bar(mid(i) - bw - 1, bw, y(0), y(Number(d.income)))} fill={first} /> : null}
              {Number(d.expenses) ? <Path d={bar(mid(i) + 1, bw, y(0), y(Number(d.expenses)))} fill={second} /> : null}
            </G>) : (['income', 'expenses'] as const).map((k, n) => <G key={k}>
              {shape === 'area' ? <Path d={`${path(k)}L${mid(data.length - 1)},${y(0)}L${mid(0)},${y(0)}Z`} fill={`url(#fade${n})`} /> : null}
              <Path d={path(k)} stroke={n ? second : first} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" fill="none" />
              <Circle cx={mid(index)} cy={y(Number(pick[k]))} r={5} fill={n ? second : first} stroke={c.card} strokeWidth={2} />
            </G>)}
            {data.map((d, i) => (i % every === 0 ? <Label key={d.from} x={mid(i)} y={height - 6} fontSize={11} fill={i === index ? c.text : c.dim} textAnchor="middle">{d.label}</Label> : null))}
          </Svg>
          <View style={{ position: 'absolute', left: AXIS, right: 0, top: 0, bottom: 0, flexDirection: 'row' }}>
            {data.map((d, i) => <Pressable key={d.from} accessibilityRole="button" accessibilityLabel={`${d.label}: ${labels.income} ${inr(d.income)}, ${labels.expenses} ${inr(d.expenses)}, ${labels.net} ${inr(d.net)}`} onPress={() => setAt(i)} style={{ flex: 1 }} />)}
          </View>
        </>;
      }}</Sized>
      <Row wrap style={{ justifyContent: 'space-between' }}>
        <Key color={first} name={labels.income} v={pick.income} />
        <Key color={second} name={labels.expenses} v={pick.expenses} />
        <View><T kind="small" tone="dim">{pick.label} {labels.net.toLowerCase()}</T><Amount v={pick.net} signed /></View>
      </Row>
    </View>
  );
}
const Dot = ({ color }: { color: string }) => <View style={{ width: 10, height: 10, borderRadius: 3, backgroundColor: color }} />;
const Key = ({ color, name, v }: { color: string; name: string; v: string }) => (
  <View><Row style={{ gap: 6 }}><Dot color={color} /><T kind="small" tone="dim">{name}</T></Row><Amount v={v} /></View>
);

/** Profit above the line, loss below it. */
export function ProfitChart({ data, height = 150 }: { data: TrendPoint[]; height?: number }) {
  const { c } = useTheme();
  const up = Math.max(...data.map((d) => Number(d.net)), 0);
  const down = Math.max(...data.map((d) => -Number(d.net)), 0);
  const top = 18, foot = FOOT + (down ? 16 : 0);
  return (
    <View accessible accessibilityLabel={data.map((d) => `${d.label}: ${inr(d.net)}`).join(', ')}>
      <Sized height={height}>{(w) => {
        const slot = w / data.length;
        const y = (v: number) => top + ((up - v) / (up + down || 1)) * (height - top - foot);
        const bw = Math.min(24, slot * 0.6);
        return (
          <Svg width={w} height={height}>
            {data.map((d, i) => {
              const v = Number(d.net), x = slot * (i + 0.5);
              return <G key={d.from}>
                {v ? <Path d={bar(x - bw / 2, bw, y(0), y(v))} fill={v < 0 ? c.bad : c.good} /> : null}
                {v ? <Label x={x} y={v < 0 ? y(v) + 13 : y(v) - 5} fontSize={10.5} fill={c.dim} textAnchor="middle">{inrShort(d.net)}</Label> : null}
                <Label x={x} y={height - 6} fontSize={11} fill={c.dim} textAnchor="middle">{d.label}</Label>
              </G>;
            })}
            <Stroke x1={0} x2={w} y1={y(0)} y2={y(0)} stroke={c.dim} strokeWidth={1} />
          </Svg>
        );
      }}</Sized>
    </View>
  );
}

interface Share { name: string; amount: string; share: string }
const SLICES = 5;

/** Shares of a whole: a ring for the shape of it, and a list that says how much. */
export function Donut({ rows, total, label, onPress }: { rows: Share[]; total: string; label: string; onPress?: (name: string) => void }) {
  const { c } = useTheme();
  const colors = useChartColors();
  const size = 176, r = 70, thick = 24;
  // Past five colours nobody can tell them apart, so the small ones share a grey.
  const color = (i: number) => (i < SLICES ? colors[i]! : c.off);
  const big = rows.slice(0, SLICES);
  const parts = [...big.map((x, i) => ({ v: Math.max(Number(x.share), 0), color: color(i) })), { v: rows.slice(SLICES).reduce((n, x) => n + Math.max(Number(x.share), 0), 0), color: c.off }].filter((p) => p.v > 0);
  const sum = parts.reduce((n, p) => n + p.v, 0) || 1;
  const round = 2 * Math.PI * r;
  const starts = parts.map((_, i) => parts.slice(0, i).reduce((n, p) => n + p.v, 0));
  return (
    <View style={{ gap: gap.l }}>
      <View style={{ alignSelf: 'center', width: size, height: size }}>
        <Svg width={size} height={size} accessible={false}>
          <G rotation={-90} origin={`${size / 2}, ${size / 2}`}>
            {parts.map((p, i) => {
              const len = (p.v / sum) * round;
              return <Circle key={i} cx={size / 2} cy={size / 2} r={r} fill="none" stroke={p.color} strokeWidth={thick} strokeDasharray={`${Math.max(len - (parts.length > 1 ? 2 : 0), 0.5)} ${round}`} strokeDashoffset={-(starts[i]! / sum) * round} />;
            })}
          </G>
        </Svg>
        <View style={{ position: 'absolute', top: 0, left: thick + 8, right: thick + 8, bottom: 0, alignItems: 'center', justifyContent: 'center' }}>
          <T kind="small" tone="dim" style={{ textAlign: 'center' }}>{label}</T><T kind="head" num lines={1}>{total.length > 10 ? inrShort(total) : inr(total)}</T>
        </View>
      </View>
      <Shares rows={rows} onPress={onPress} color={color} />
    </View>
  );
}

/** Shares of a whole as labelled bars. */
export function Shares({ rows, onPress, color }: { rows: Share[]; onPress?: (name: string) => void; color?: (i: number) => string }) {
  const { c } = useTheme();
  const colors = useChartColors();
  const max = Math.max(...rows.map((r) => Number(r.share)), 0.1);
  return (
    <View style={{ gap: gap.m }}>
      {rows.map((r, i) => (
        <Pressable key={r.name} disabled={!onPress} accessibilityRole={onPress ? 'button' : undefined} onPress={() => onPress?.(r.name)} style={{ gap: 5, minHeight: 40, justifyContent: 'center' }}>
          <Row style={{ justifyContent: 'space-between' }}>
            <Row style={{ flexShrink: 1 }}>{color ? <Dot color={color(i)} /> : null}<T lines={1} style={{ flexShrink: 1 }}>{r.name}</T></Row>
            <Row><T kind="small" tone="dim" num>{r.share}%</T><Amount v={r.amount} /></Row>
          </Row>
          {color ? null : <Track part={Number(r.share) / max} color={colors[0]!} bg={c.sunken} />}
        </Pressable>
      ))}
    </View>
  );
}
const Track = ({ part, color, bg }: { part: number; color: string; bg: string }) => (
  <View style={{ height: 8, borderRadius: 4, backgroundColor: bg }}><View style={{ height: 8, borderRadius: 4, backgroundColor: color, width: `${Math.max(Math.min(part, 1), 0) * 100}%` }} /></View>
);

/** Profit of each group of events, best first. */
export function PartBars({ rows }: { rows: EventPart[] }) {
  const { c } = useTheme();
  const max = Math.max(...rows.map((r) => Math.abs(Number(r.profit))), 1);
  return (
    <View style={{ gap: gap.l }}>
      {rows.map((r) => (
        <View key={r.name} accessible style={{ gap: 5 }}>
          <Row style={{ justifyContent: 'space-between' }}><T lines={1} style={{ flexShrink: 1 }}>{r.name}</T><Amount v={r.profit} signed /></Row>
          <Track part={Math.abs(Number(r.profit)) / max} color={isNeg(r.profit) ? c.bad : c.good} bg={c.sunken} />
          <T kind="small" tone="dim" num>{r.events === 1 ? '1 event' : `${r.events} events`} · {inr(r.revenue)} revenue{r.margin ? ` · ${r.margin}% margin` : ''}</T>
        </View>
      ))}
    </View>
  );
}

/** Price and cost per guest on one scale; the bar between them is the profit, or the loss. */
export function PriceCost({ rows, onPress }: { rows: PerGuest[]; onPress?: (r: PerGuest) => void }) {
  const { c } = useTheme();
  const [price, cost] = useChartColors() as [string, string];
  const max = Math.max(...rows.flatMap((r) => [Number(r.price), Number(r.cost)]), 1);
  const at = (v: string) => `${(Math.max(Number(v), 0) / max) * 100}%` as const;
  return (
    <View style={{ gap: gap.l }}>
      <Row style={{ gap: gap.l }}><Row style={{ gap: 6 }}><Dot color={price} /><T kind="small" tone="dim">Price</T></Row><Row style={{ gap: 6 }}><Dot color={cost} /><T kind="small" tone="dim">Cost</T></Row></Row>
      {rows.map((r, i) => {
        const [lo, hi] = Number(r.price) < Number(r.cost) ? [r.price, r.cost] : [r.cost, r.price];
        return (
          <Pressable key={r.id ?? i} disabled={!onPress} accessibilityRole={onPress ? 'button' : undefined} onPress={() => onPress?.(r)} style={{ gap: 6 }}>
            <Row style={{ justifyContent: 'space-between' }}><T lines={1} style={{ flexShrink: 1 }}>{r.name}</T><T kind="small" tone="dim" num>{r.guests} guests</T></Row>
            <View style={{ height: 14, marginHorizontal: 7, justifyContent: 'center' }}>
              <View style={{ height: 1, marginHorizontal: -7, backgroundColor: c.line }} />
              <View style={{ position: 'absolute', height: 6, left: at(lo), width: `${((Number(hi) - Math.max(Number(lo), 0)) / max) * 100}%`, backgroundColor: isNeg(r.profit) ? c.badSoft : c.goodSoft }} />
              {([[r.cost, cost], [r.price, price]] as const).map(([v, color]) => <View key={color} style={{ position: 'absolute', left: at(v), marginLeft: -7, width: 14, height: 14, borderRadius: 7, backgroundColor: color, borderWidth: 2, borderColor: c.card }} />)}
            </View>
            <T kind="small" tone="dim" num>{inr(r.price)} price · {inr(r.cost)} cost · <T kind="small" num tone={isNeg(r.profit) ? 'bad' : 'good'}>{inr(r.profit)} {isNeg(r.profit) ? 'loss' : 'profit'}</T></T>
          </Pressable>
        );
      })}
    </View>
  );
}
