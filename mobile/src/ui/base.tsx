import Ionicons from '@expo/vector-icons/Ionicons';
import { router, Stack } from 'expo-router';
import { useHeaderHeight } from 'expo-router/react-navigation';
import type { ComponentProps, ReactNode } from 'react';
import { ActivityIndicator, FlatList, KeyboardAvoidingView, Pressable, RefreshControl, ScrollView, Text, View, type StyleProp, type TextStyle, type ViewStyle } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { queryClient } from '@/lib/api';
import { inr, isNeg, isZero, label } from '@/lib/format';
import { gap, MAX_WIDTH, radius, TAP, useTheme, type Colors } from './theme';

export type IconName = ComponentProps<typeof Ionicons>['name'];
// The only place that knows which icon library is used.
export const Icon = ({ name, size = 22, color }: { name: IconName; size?: number; color?: string }) => {
  const { c } = useTheme();
  return <Ionicons name={name} size={size} color={color ?? c.text} />;
};

const kinds = {
  hero: { fontSize: 34, fontWeight: '700', letterSpacing: -0.8 },
  title: { fontSize: 22, fontWeight: '700', letterSpacing: -0.3 },
  head: { fontSize: 17, fontWeight: '600' },
  body: { fontSize: 16 },
  strong: { fontSize: 16, fontWeight: '600' },
  small: { fontSize: 13.5 },
} as const satisfies Record<string, TextStyle>;

type Tone = 'text' | 'dim' | 'good' | 'bad' | 'warn' | 'brand' | 'onBrand';
export function T({ children, kind = 'body', tone = 'text', style, lines, num, right }: {
  children?: ReactNode; kind?: keyof typeof kinds; tone?: Tone; style?: StyleProp<TextStyle>; lines?: number; num?: boolean; right?: boolean;
}) {
  const { c } = useTheme();
  return (
    <Text numberOfLines={lines} maxFontSizeMultiplier={1.5}
      style={[kinds[kind], { color: c[tone] }, num && { fontVariant: ['tabular-nums'] }, right && { textAlign: 'right' }, style]}>
      {children}
    </Text>
  );
}

/** An amount. `signed` colours it green or red as profit or loss. */
export function Amount({ v, kind = 'strong', signed, tone, style }: {
  v?: string | null; kind?: keyof typeof kinds; signed?: boolean; tone?: Tone; style?: StyleProp<TextStyle>;
}) {
  return <T kind={kind} num style={style} tone={tone ?? (signed && !isZero(v) ? (isNeg(v) ? 'bad' : 'good') : 'text')}>{inr(v)}</T>;
}

export const Row = ({ children, style, wrap }: { children: ReactNode; style?: StyleProp<ViewStyle>; wrap?: boolean }) => (
  <View style={[{ flexDirection: 'row', alignItems: 'center', gap: gap.s }, wrap && { flexWrap: 'wrap' }, style]}>{children}</View>
);

export function Card({ children, style, onPress, flush }: { children: ReactNode; style?: StyleProp<ViewStyle>; onPress?: () => void; flush?: boolean }) {
  const { c } = useTheme();
  const s: ViewStyle = { backgroundColor: c.card, borderRadius: radius.m, borderWidth: 1, borderColor: c.line, padding: flush ? 0 : gap.l, gap: flush ? 0 : gap.m, overflow: 'hidden' };
  if (!onPress) return <View style={[s, style]}>{children}</View>;
  return <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [s, pressed && { opacity: 0.7 }, style]}>{children}</Pressable>;
}

export function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <View style={{ gap: gap.s }}>
      <Row style={{ justifyContent: 'space-between', minHeight: 32 }}>
        <View accessibilityRole="header" style={{ flexShrink: 1 }}><T kind="head">{title}</T></View>
        {action}
      </Row>
      {children}
    </View>
  );
}

export function LinkText({ children, onPress }: { children: string; onPress: () => void }) {
  return <Pressable accessibilityRole="button" onPress={onPress} hitSlop={14}><T kind="small" tone="brand" style={{ fontWeight: '600' }}>{children}</T></Pressable>;
}

/** One line of a list: icon, title, detail, and something on the right. */
export function Item({ icon, title, sub, right, onPress, last, tone, dim }: {
  icon?: IconName; title: string; sub?: ReactNode; right?: ReactNode; onPress?: () => void; last?: boolean; tone?: 'bad'; dim?: boolean;
}) {
  const { c } = useTheme();
  return (
    <Pressable disabled={!onPress} accessibilityRole={onPress ? 'button' : undefined} onPress={onPress}
      style={({ pressed }) => ({ flexDirection: 'row', alignItems: 'center', gap: gap.m, paddingHorizontal: gap.l, paddingVertical: gap.m, minHeight: 58,
        backgroundColor: pressed ? c.sunken : 'transparent', borderBottomWidth: last ? 0 : 1, borderColor: c.line, opacity: dim ? 0.55 : 1 })}>
      {icon ? <Icon name={icon} color={tone ? c.bad : c.brand} /> : null}
      <View style={{ flex: 1, gap: 2 }}>
        <T tone={tone ?? 'text'} lines={2} style={{ fontWeight: '500' }}>{title}</T>
        {typeof sub === 'string' ? (sub ? <T kind="small" tone="dim" lines={2}>{sub}</T> : null) : sub}
      </View>
      {right !== undefined ? right : (onPress ? <Icon name="chevron-forward" size={18} color={c.dim} /> : null)}
    </Pressable>
  );
}

export const Line = ({ k, children, strong }: { k: string; children: ReactNode; strong?: boolean }) => (
  <Row style={{ justifyContent: 'space-between', alignItems: 'baseline', gap: gap.l }}>
    <T tone={strong ? 'text' : 'dim'} kind={strong ? 'strong' : 'body'} style={{ flexShrink: 1 }}>{k}</T>
    {typeof children === 'string' ? <T right style={{ flexShrink: 1 }}>{children}</T> : children}
  </Row>
);

const statusTone: Record<string, 'good' | 'bad' | 'warn' | 'brand' | 'dim'> = {
  confirmed: 'brand', in_progress: 'warn', completed: 'good', cancelled: 'bad', quotation_pending: 'dim', inquiry: 'dim',
  fully_paid: 'good', partially_paid: 'warn', unpaid: 'bad', refunded: 'dim', issued: 'good', draft: 'warn',
};
export function Badge({ v, text }: { v: string; text?: string }) {
  const { c } = useTheme();
  const t = statusTone[v] ?? 'dim';
  const bg: Record<string, string> = { good: c.goodSoft, bad: c.badSoft, warn: c.warnSoft, brand: c.brandSoft, dim: c.sunken };
  return <View style={{ backgroundColor: bg[t], borderRadius: 6, paddingHorizontal: 8, paddingVertical: 3, alignSelf: 'flex-start' }}>
    <T kind="small" tone={t} style={{ fontWeight: '600', fontSize: 12.5 }}>{text ?? label(v)}</T>
  </View>;
}

export function Button({ title, onPress, icon, kind = 'primary', busy, disabled, style }: {
  title: string; onPress: () => void; icon?: IconName; kind?: 'primary' | 'action' | 'quiet' | 'danger'; busy?: boolean; disabled?: boolean; style?: StyleProp<ViewStyle>;
}) {
  const { c } = useTheme();
  const [bg, fg] = { primary: [c.brand, c.onBrand], action: [c.action, c.onAction], quiet: [c.sunken, c.text], danger: [c.badSoft, c.bad] }[kind];
  const off = busy || disabled;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={title} accessibilityState={{ disabled: !!off, busy: !!busy }} disabled={off} onPress={onPress}
      style={({ pressed }) => [{ minHeight: TAP, borderRadius: radius.s, backgroundColor: bg, paddingHorizontal: gap.l, flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: gap.s,
        opacity: disabled ? 0.45 : pressed ? 0.8 : 1 }, style]}>
      {busy ? <ActivityIndicator color={fg} /> : icon ? <Icon name={icon} size={20} color={fg} /> : null}
      <Text maxFontSizeMultiplier={1.3} numberOfLines={1} style={{ color: fg, fontSize: 16, fontWeight: '600' }}>{title}</Text>
    </Pressable>
  );
}

export function IconButton({ icon, name, onPress, badge }: { icon: IconName; name: string; onPress: () => void; badge?: number }) {
  const { c } = useTheme();
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={badge ? `${name}, ${badge} new` : name} onPress={onPress}
      style={({ pressed }) => ({ width: TAP, height: TAP, alignItems: 'center', justifyContent: 'center', opacity: pressed ? 0.6 : 1 })}>
      <Icon name={icon} />
      {badge ? <View style={{ position: 'absolute', top: 6, right: 4, minWidth: 18, height: 18, borderRadius: 9, backgroundColor: c.bad, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 4 }}>
        <Text allowFontScaling={false} style={{ color: c.card, fontSize: 11, fontWeight: '700' }}>{badge > 99 ? '99+' : badge}</Text>
      </View> : null}
    </Pressable>
  );
}

export function Empty({ icon = 'file-tray-outline', title, body, action }: { icon?: IconName; title: string; body?: string; action?: ReactNode }) {
  const { c } = useTheme();
  return (
    <View style={{ alignItems: 'center', padding: gap.xl, gap: gap.s }}>
      <Icon name={icon} size={34} color={c.dim} />
      <T kind="strong" style={{ textAlign: 'center' }}>{title}</T>
      {body ? <T kind="small" tone="dim" style={{ textAlign: 'center', maxWidth: 320 }}>{body}</T> : null}
      {action}
    </View>
  );
}

interface Q { isPending: boolean; error: Error | null; refetch: () => unknown; data?: unknown }
/** Loading and error states for a query; renders children once there is data. */
export function Load({ q, children }: { q: Q; children: ReactNode }) {
  const { c } = useTheme();
  if (q.data !== undefined) return <>{children}</>;
  if (q.error) return <Empty icon="cloud-offline-outline" title="Couldn't load this" body={q.error.message} action={<Button kind="quiet" title="Try again" onPress={() => void q.refetch()} />} />;
  return <View style={{ padding: gap.xl * 2 }}><ActivityIndicator color={c.brand} accessibilityLabel="Loading" /></View>;
}

const useRefresh = () => {
  const { c } = useTheme();
  return <RefreshControl refreshing={false} tintColor={c.brand} onRefresh={() => void queryClient.invalidateQueries()} />;
};

/** A pushed page. `footer` stays within thumb reach above the bottom edge. */
export function Screen({ title, right, children, footer, tab }: { title?: string; right?: ReactNode; children: ReactNode; footer?: ReactNode; tab?: boolean }) {
  const { c } = useTheme();
  const inset = useSafeAreaInsets();
  const header = useHeaderHeight();
  const refresh = useRefresh();
  return (
    <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={tab ? 0 : header} style={{ flex: 1, backgroundColor: c.bg }}>
      {tab ? <TabHeader title={title ?? ''} right={right} /> : <Stack.Screen options={{ title: title ?? '', headerRight: () => right }} />}
      <ScrollView refreshControl={refresh} keyboardShouldPersistTaps="handled"
        contentContainerStyle={{ padding: gap.l, paddingBottom: gap.xl + (footer || tab ? 0 : inset.bottom), gap: gap.xl, width: '100%', maxWidth: MAX_WIDTH, alignSelf: 'center' }}>
        {children}
      </ScrollView>
      {footer ? <Footer bottom={tab ? 0 : inset.bottom}>{footer}</Footer> : null}
    </KeyboardAvoidingView>
  );
}

function Footer({ children, bottom }: { children: ReactNode; bottom: number }) {
  const { c } = useTheme();
  return <View style={{ borderTopWidth: 1, borderColor: c.line, backgroundColor: c.card, paddingBottom: Math.max(bottom, gap.m) }}>
    <View style={{ padding: gap.m, paddingBottom: 0, gap: gap.s, width: '100%', maxWidth: MAX_WIDTH, alignSelf: 'center' }}>{children}</View>
  </View>;
}

export function TabHeader({ title, right }: { title: string; right?: ReactNode }) {
  const inset = useSafeAreaInsets();
  return (
    <Row style={{ paddingTop: inset.top + gap.s, paddingLeft: gap.l, paddingRight: gap.s, minHeight: inset.top + 60, justifyContent: 'space-between', width: '100%', maxWidth: MAX_WIDTH, alignSelf: 'center' }}>
      <View accessibilityRole="header" style={{ flex: 1 }}><T kind="title" lines={1}>{title}</T></View>
      <Row style={{ gap: 0 }}>{right}</Row>
    </Row>
  );
}

/** A searchable, endlessly scrolling page of records. */
export function ListScreen<X>({ title, right, tab, top, q, row, id, empty, footer }: {
  title: string; right?: ReactNode; tab?: boolean; top?: ReactNode; id: (x: X) => string; row: (x: X, last: boolean) => ReactNode; empty: ReactNode; footer?: ReactNode;
  q: Q & { rows: X[]; hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => unknown };
}) {
  const { c } = useTheme();
  const inset = useSafeAreaInsets();
  const header = useHeaderHeight();
  const refresh = useRefresh();
  return (
    <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={tab ? 0 : header} style={{ flex: 1, backgroundColor: c.bg }}>
      {tab ? <TabHeader title={title} right={right} /> : <Stack.Screen options={{ title, headerRight: () => right }} />}
      {top ? <View style={{ padding: gap.l, paddingTop: tab ? gap.xs : gap.l, paddingBottom: gap.s, gap: gap.m, width: '100%', maxWidth: MAX_WIDTH, alignSelf: 'center' }}>{top}</View> : null}
      <FlatList data={q.rows} keyExtractor={id} refreshControl={refresh} keyboardShouldPersistTaps="handled" keyboardDismissMode="on-drag"
        onEndReached={() => { if (q.hasNextPage && !q.isFetchingNextPage) void q.fetchNextPage(); }}
        renderItem={({ item, index }) => {
          const last = index === q.rows.length - 1;
          return <View style={{ backgroundColor: c.card, borderColor: c.line, borderLeftWidth: 1, borderRightWidth: 1, overflow: 'hidden',
            ...(index === 0 && { borderTopWidth: 1, borderTopLeftRadius: radius.m, borderTopRightRadius: radius.m }),
            ...(last && { borderBottomWidth: 1, borderBottomLeftRadius: radius.m, borderBottomRightRadius: radius.m }) }}>{row(item, last)}</View>;
        }}
        contentContainerStyle={{ padding: gap.l, paddingTop: gap.s, paddingBottom: gap.xl + (tab ? 0 : inset.bottom), width: '100%', maxWidth: MAX_WIDTH, alignSelf: 'center' }}
        ListEmptyComponent={<Load q={q}>{empty}</Load>}
        ListFooterComponent={q.isFetchingNextPage ? <ActivityIndicator style={{ margin: gap.l }} color={c.brand} /> : undefined} />
      {footer ? <Footer bottom={tab ? 0 : inset.bottom}>{footer}</Footer> : null}
    </KeyboardAvoidingView>
  );
}

/** Goes back, or home when the page was opened directly. */
export const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));
export type { Colors };
