import { useFonts } from 'expo-font';
import { memo, useState } from 'react';
import { ActivityIndicator, Image, Text, View } from 'react-native';
import type { Drawing, Layout, Mark } from '@/lib/types';
import { gap, useTheme } from './theme';

export const LAYOUTS = [['modern', 'Modern'], ['classic', 'Bill book'], ['detailed', 'Detailed'], ['minimal', 'Minimal']] as const satisfies readonly (readonly [Layout, string])[];

// The files the server uses for the PDF, so text has the same width here.
const FONTS = { 'Inter-Regular': require('../../assets/fonts/Inter-Regular.ttf'), 'Inter-Bold': require('../../assets/fonts/Inter-Bold.ttf') };
const ASCENT = 0.96875, HEIGHT = 1.21; // of Inter, as parts of the font size
const POINT = 25.4 / 72;

/** An invoice exactly as it prints, drawn as wide as there is room. */
export function Paper({ d, label }: { d: Drawing; label: string }) {
  const { c } = useTheme();
  const [ready] = useFonts(FONTS);
  const [width, setWidth] = useState(0);
  return (
    <View onLayout={(e) => setWidth(e.nativeEvent.layout.width)} accessible accessibilityRole="image" accessibilityLabel={label} style={{ minHeight: 120 }}>
      {!ready || !width ? <ActivityIndicator color={c.brand} style={{ margin: gap.xl }} /> : (
        <View style={{ gap: gap.m, width: width }}>
          {d.pages.map((p, i) => <Page key={i} ops={p.ops} logo={d.logo} k={(width) / d.width} w={width} h={(width * d.height) / d.width} />)}
        </View>
      )}
    </View>
  );
}

const Page = memo(function Page({ ops, logo, k, w, h }: { ops: Mark[]; logo: string | null; k: number; w: number; h: number }) {
  return (
    <View importantForAccessibility="no-hide-descendants" style={{ width: w, height: h, backgroundColor: '#FFFFFF', overflow: 'hidden', borderRadius: 4 }}>
      {ops.map((o, i) => <Draw key={i} o={o} k={k} w={w} logo={logo} />)}
    </View>
  );
});

function Draw({ o, k, w, logo }: { o: Mark; k: number; w: number; logo: string | null }) {
  const at = { position: 'absolute' as const, left: o.x * k, top: o.y * k };
  const box = { width: (o.w ?? 0) * k, height: (o.h ?? 0) * k };
  if (o.t === 'rect') return <View style={[at, box, { borderRadius: (o.r ?? 0) * k, backgroundColor: o.c ?? 'transparent', borderWidth: o.k ? Math.max(0.2 * k, 0.5) : 0, borderColor: o.k }]} />;
  if (o.t === 'line') return <View style={[at, { width: Math.max(box.width, 0.2 * k, 0.5), height: Math.max(box.height, 0.2 * k, 0.5), backgroundColor: o.c }]} />;
  if (o.t === 'logo') return logo ? <Image source={{ uri: `data:image/png;base64,${logo}` }} style={[at, box]} resizeMode="stretch" /> : null;
  const size = (o.s ?? 9) * POINT * k;
  // Wider than any text, so a phone rounding differently can't cut or wrap it.
  const left = o.a === 'r' ? o.x * k - w : o.a === 'c' ? o.x * k - w / 2 : o.x * k;
  return (
    <Text allowFontScaling={false} numberOfLines={1} style={{ position: 'absolute', left, top: o.y * k - size * ASCENT, width: w, textAlign: o.a === 'r' ? 'right' : o.a === 'c' ? 'center' : 'left',
      fontFamily: o.b ? 'Inter-Bold' : 'Inter-Regular', fontSize: size, lineHeight: size * HEIGHT, color: o.c, includeFontPadding: false }}>{o.v}</Text>
  );
}
