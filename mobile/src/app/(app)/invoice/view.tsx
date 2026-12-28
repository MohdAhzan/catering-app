import { Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { ScrollView, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { qs, useGet } from '@/lib/api';
import type { Drawing } from '@/lib/types';
import { IconButton, Load, Row } from '@/ui/base';
import { Paper } from '@/ui/paper';
import { gap, useTheme } from '@/ui/theme';

const STEPS = [1, 1.6, 2.4, 3.4];

/** An invoice on the whole screen, for showing it to a customer or reading the small print. */
export default function InvoiceView() {
  const { id, layout, revision } = useLocalSearchParams<{ id: string; layout?: string; revision?: string }>();
  const { c } = useTheme();
  const inset = useSafeAreaInsets();
  const [step, setStep] = useState(0);
  const q = useGet<Drawing>(`/invoices/${id}/preview${qs({ layout, revision })}`);
  return (
    <View style={{ flex: 1, backgroundColor: c.sunken }}>
      <Stack.Screen options={{ title: 'Invoice', headerRight: () => (
        <Row style={{ gap: 0 }}>
          <IconButton icon="remove-circle-outline" name="Smaller" onPress={() => setStep(Math.max(step - 1, 0))} />
          <IconButton icon="add-circle-outline" name="Larger" onPress={() => setStep(Math.min(step + 1, STEPS.length - 1))} />
        </Row>) }} />
      <Load q={q}>
        {q.data ? (
          <ScrollView contentContainerStyle={{ paddingVertical: gap.m, paddingBottom: gap.m + inset.bottom }}>
            <Zoomed d={q.data} zoom={STEPS[step]!} />
          </ScrollView>
        ) : null}
      </Load>
    </View>
  );
}

function Zoomed({ d, zoom }: { d: Drawing; zoom: number }) {
  const [width, setWidth] = useState(0);
  return (
    <View onLayout={(e) => setWidth(Math.min(e.nativeEvent.layout.width - 2 * gap.s, 900))}>
      <ScrollView horizontal contentContainerStyle={{ paddingHorizontal: gap.s, flexGrow: 1, justifyContent: 'center' }}>
        {width ? <View style={{ width: width * zoom }}><Paper d={d} label="Invoice" /></View> : null}
      </ScrollView>
    </View>
  );
}
