import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Pressable, ScrollView, Switch as NativeSwitch, TextInput, View, type KeyboardTypeOptions } from 'react-native';
import { cleanDecimal, day, fromUTC, toUTC } from '@/lib/format';
import { Button, Empty, Icon, IconButton, Item, Row, T } from './base';
import { Sheet } from './overlays';
import { gap, radius, TAP, useTheme } from './theme';

const useBox = () => {
  const { c } = useTheme();
  return { minHeight: TAP, borderRadius: radius.s, borderWidth: 1, borderColor: c.line, backgroundColor: c.card, paddingHorizontal: gap.m } as const;
};
const Labeled = ({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) => (
  <View style={{ gap: 6 }}>
    <T kind="small" tone="dim" style={{ fontWeight: '500' }}>{label}</T>
    {children}
    {hint ? <T kind="small" tone="dim">{hint}</T> : null}
  </View>
);

export function Field({ label, value, onChange, hint, lines, keyboard, secure, autoFocus, placeholder, complete }: {
  label: string; value: string; onChange: (v: string) => void; hint?: string; lines?: number; keyboard?: KeyboardTypeOptions; secure?: boolean; autoFocus?: boolean; placeholder?: string;
  complete?: 'email' | 'current-password' | 'new-password' | 'off';
}) {
  const { c } = useTheme();
  const box = useBox();
  const plain = secure || keyboard === 'email-address';
  return (
    <Labeled label={label} hint={hint}>
      <TextInput accessibilityLabel={label} value={value} onChangeText={onChange} multiline={!!lines} keyboardType={keyboard} secureTextEntry={secure} autoFocus={autoFocus}
        placeholder={placeholder} placeholderTextColor={c.dim} autoCapitalize={plain ? 'none' : 'sentences'} autoCorrect={!plain} autoComplete={complete} maxFontSizeMultiplier={1.5}
        style={[box, { color: c.text, fontSize: 16, paddingVertical: gap.m }, lines ? { minHeight: 24 * lines + 24, textAlignVertical: 'top' } : null]} />
    </Labeled>
  );
}

/** Amount or quantity entry. `big` is for the one number a form is about. */
export function NumberField({ label, value, onChange, big, money = true, places = 2, hint, autoFocus }: {
  label: string; value: string; onChange: (v: string) => void; big?: boolean; money?: boolean; places?: number; hint?: string; autoFocus?: boolean;
}) {
  const { c } = useTheme();
  const box = useBox();
  return (
    <Labeled label={label} hint={hint}>
      <Row style={[box, { gap: 6 }, big ? { minHeight: 72 } : null]}>
        {money ? <T tone="dim" kind={big ? 'title' : 'body'}>₹</T> : null}
        <TextInput accessibilityLabel={label} value={value} onChangeText={(t) => onChange(cleanDecimal(t, places))} keyboardType="decimal-pad" autoFocus={autoFocus} placeholder="0" placeholderTextColor={c.dim}
          maxFontSizeMultiplier={1.3} style={{ flex: 1, minWidth: 0, color: c.text, fontSize: big ? 32 : 16, fontWeight: big ? '700' : '400', fontVariant: ['tabular-nums'], paddingVertical: gap.s, outlineWidth: 0 }} />
      </Row>
    </Labeled>
  );
}

export interface Option { id: string; name: string; sub?: string }

/** Picks from a list in a bottom sheet, with search once the list is long. */
export function Select({ label, value, options, onChange, placeholder = 'Choose', optional, hint, onSearch, extra, shown }: {
  label: string; value: string | null | undefined; options: Option[]; onChange: (id: string | null) => void; placeholder?: string; optional?: string; hint?: string;
  onSearch?: (q: string) => void; extra?: (close: () => void) => ReactNode; shown?: string;
}) {
  const { c } = useTheme();
  const box = useBox();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const chosen = options.find((o) => o.id === value)?.name ?? (value ? shown : undefined);
  const list = onSearch ? options : options.filter((o) => `${o.name} ${o.sub ?? ''}`.toLowerCase().includes(q.trim().toLowerCase()));
  const search = (t: string) => { setQ(t); onSearch?.(t); };
  const close = () => { setOpen(false); search(''); };
  return (
    <Labeled label={label} hint={hint}>
      <Pressable accessibilityRole="button" accessibilityLabel={`${label}: ${chosen ?? placeholder}`} onPress={() => setOpen(true)} style={[box, { flexDirection: 'row', alignItems: 'center', gap: gap.s }]}>
        <T tone={chosen ? 'text' : 'dim'} lines={1} style={{ flex: 1 }}>{chosen ?? placeholder}</T>
        <Icon name="chevron-down" size={18} color={c.dim} />
      </Pressable>
      <Sheet open={open} onClose={close} title={label}>
        {onSearch || options.length > 8 ? <Search value={q} onChange={search} /> : null}
        {extra?.(close)}
        <View style={{ marginHorizontal: -gap.l }}>
          {optional ? <Item title={optional} right={value ? <View /> : <Icon name="checkmark" color={c.brand} />} onPress={() => { onChange(null); close(); }} /> : null}
          {list.map((o, i) => <Item key={o.id} title={o.name} sub={o.sub} last={i === list.length - 1} right={o.id === value ? <Icon name="checkmark" color={c.brand} /> : <View />} onPress={() => { onChange(o.id); close(); }} />)}
          {list.length === 0 ? <Empty title="Nothing matches" /> : null}
        </View>
      </Sheet>
    </Labeled>
  );
}

export function Search({ value, onChange, placeholder = 'Search' }: { value: string; onChange: (v: string) => void; placeholder?: string }) {
  const { c } = useTheme();
  const box = useBox();
  return (
    <Row style={[box, { backgroundColor: c.sunken, borderColor: c.sunken }]}>
      <Icon name="search" size={18} color={c.dim} />
      <TextInput accessibilityLabel={placeholder} value={value} onChangeText={onChange} placeholder={placeholder} placeholderTextColor={c.dim} autoCorrect={false} returnKeyType="search" maxFontSizeMultiplier={1.4}
        style={{ flex: 1, minWidth: 0, color: c.text, fontSize: 16, paddingVertical: gap.m, outlineWidth: 0 }} />
      {value ? <Pressable accessibilityRole="button" accessibilityLabel="Clear search" hitSlop={12} onPress={() => onChange('')}><Icon name="close-circle" size={18} color={c.dim} /></Pressable> : null}
    </Row>
  );
}

/** Waits for a pause in typing, so searching doesn't send a request per key. */
export function useDebounced<X>(v: X, ms = 300): X {
  const [d, setD] = useState(v);
  useEffect(() => {
    const t = setTimeout(() => setD(v), ms);
    return () => clearTimeout(t);
  }, [v, ms]);
  return d;
}

/** One tap to choose; scrolls sideways when there are many, or wraps. */
export function Chips<K extends string>({ options, value, onChange, wrap }: { options: readonly (readonly [K, string])[]; value: K | null; onChange: (k: K) => void; wrap?: boolean }) {
  const { c } = useTheme();
  const chips = options.map(([k, name]) => {
    const on = k === value;
    return (
      <Pressable key={k} accessibilityRole="radio" accessibilityState={{ checked: on }} onPress={() => onChange(k)}
        style={{ minHeight: 40, justifyContent: 'center', borderRadius: 20, paddingHorizontal: 14, borderWidth: 1, borderColor: on ? c.brand : c.line, backgroundColor: on ? c.brand : c.card }}>
        <T kind="small" tone={on ? 'onBrand' : 'text'} style={{ fontWeight: '500', fontSize: 14.5 }}>{name}</T>
      </Pressable>
    );
  });
  if (wrap) return <Row wrap>{chips}</Row>;
  return <ScrollView horizontal showsHorizontalScrollIndicator={false} keyboardShouldPersistTaps="handled" style={{ flexGrow: 0, marginHorizontal: -gap.l }} contentContainerStyle={{ gap: gap.s, paddingHorizontal: gap.l }}>{chips}</ScrollView>;
}

export function Segments<K extends string>({ options, value, onChange }: { options: readonly (readonly [K, string])[]; value: K; onChange: (k: K) => void }) {
  const { c } = useTheme();
  return (
    <View style={{ flexDirection: 'row', backgroundColor: c.sunken, borderRadius: radius.s, padding: 3 }}>
      {options.map(([k, name]) => (
        <Pressable key={k} accessibilityRole="tab" accessibilityState={{ selected: k === value }} onPress={() => onChange(k)}
          style={{ flex: 1, minHeight: 42, borderRadius: radius.s - 2, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 4, backgroundColor: k === value ? c.card : 'transparent' }}>
          <T kind="small" lines={1} tone={k === value ? 'text' : 'dim'} style={{ fontWeight: '600' }}>{name}</T>
        </Pressable>
      ))}
    </View>
  );
}

export function Toggle({ label, value, onChange, hint, disabled }: { label: string; value: boolean; onChange: (v: boolean) => void; hint?: string; disabled?: boolean }) {
  const { c } = useTheme();
  return (
    <Row style={{ minHeight: TAP, justifyContent: 'space-between', gap: gap.l }}>
      <View style={{ flex: 1 }}><T>{label}</T>{hint ? <T kind="small" tone="dim">{hint}</T> : null}</View>
      <NativeSwitch accessibilityLabel={label} value={value} onValueChange={onChange} disabled={disabled} trackColor={{ true: c.brand, false: c.off }} thumbColor="#FFFFFF" />
    </Row>
  );
}

/** A month calendar drawn in the app, so it looks and works the same everywhere. */
export function DateField({ label, value, onChange, max, min, optional, hint }: {
  label: string; value: string | null; onChange: (d: string | null) => void; max?: string; min?: string; optional?: string; hint?: string;
}) {
  const { c } = useTheme();
  const box = useBox();
  const [open, setOpen] = useState(false);
  const [month, setMonth] = useState('');
  const show = () => { setMonth((value ?? max ?? fromUTC(new Date())).slice(0, 7)); setOpen(true); };
  const shift = (n: number) => {
    const d = toUTC(month + '-01');
    d.setUTCMonth(d.getUTCMonth() + n);
    setMonth(fromUTC(d).slice(0, 7));
  };
  let cells: (string | null)[] = [];
  if (month) {
    const first = toUTC(month + '-01');
    const count = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
    cells = [...Array((first.getUTCDay() + 6) % 7).fill(null), ...Array.from({ length: count }, (_, i) => `${month}-${String(i + 1).padStart(2, '0')}`)];
    while (cells.length % 7) cells.push(null);
  }
  return (
    <Labeled label={label} hint={hint}>
      <Pressable accessibilityRole="button" accessibilityLabel={`${label}: ${value ? day(value) : (optional ?? 'not set')}`} onPress={show} style={[box, { flexDirection: 'row', alignItems: 'center', gap: gap.s }]}>
        <T style={{ flex: 1 }} lines={1} tone={value ? 'text' : 'dim'}>{value ? day(value, { weekday: true }) : (optional ?? 'Choose a date')}</T>
        <Icon name="calendar-outline" size={18} color={c.dim} />
      </Pressable>
      <Sheet open={open} onClose={() => setOpen(false)} title={label}>
        <Row style={{ justifyContent: 'space-between' }}>
          <IconButton icon="chevron-back" name="Previous month" onPress={() => shift(-1)} />
          <T kind="strong">{month ? day(month + '-01').slice(2) : ''}</T>
          <IconButton icon="chevron-forward" name="Next month" onPress={() => shift(1)} />
        </Row>
        <View>
          <Row style={{ gap: 0 }}>{['M', 'T', 'W', 'T', 'F', 'S', 'S'].map((d, i) => <View key={i} style={{ flex: 1, alignItems: 'center' }}><T kind="small" tone="dim">{d}</T></View>)}</Row>
          {Array.from({ length: cells.length / 7 }, (_, w) => (
            <Row key={w} style={{ gap: 0 }}>
              {cells.slice(w * 7, w * 7 + 7).map((d, i) => {
                if (!d) return <View key={i} style={{ flex: 1 }} />;
                const off = (!!max && d > max) || (!!min && d < min);
                const on = d === value;
                return (
                  <Pressable key={i} accessibilityRole="button" accessibilityLabel={day(d, { weekday: true })} accessibilityState={{ selected: on, disabled: off }} disabled={off} onPress={() => { onChange(d); setOpen(false); }}
                    style={{ flex: 1, height: 44, alignItems: 'center', justifyContent: 'center' }}>
                    <View style={{ width: 40, height: 40, borderRadius: 20, alignItems: 'center', justifyContent: 'center', backgroundColor: on ? c.brand : 'transparent', opacity: off ? 0.3 : 1 }}>
                      <T tone={on ? 'onBrand' : 'text'} num>{Number(d.slice(8))}</T>
                    </View>
                  </Pressable>
                );
              })}
            </Row>
          ))}
        </View>
        {optional ? <Button kind="quiet" title={optional} onPress={() => { onChange(null); setOpen(false); }} /> : null}
      </Sheet>
    </Labeled>
  );
}

/** Form state that fills in once when the record arrives, then belongs to the person typing. */
export function useForm<F extends object>(blank: F, loaded?: F) {
  const [f, setF] = useState(loaded ?? blank);
  const filled = useRef(!!loaded);
  useEffect(() => {
    if (loaded && !filled.current) {
      filled.current = true;
      setF(loaded);
    }
  }, [loaded]);
  const set = <K extends keyof F>(k: K) => (v: F[K]) => setF((o) => ({ ...o, [k]: v }));
  return { f, set, setF };
}
