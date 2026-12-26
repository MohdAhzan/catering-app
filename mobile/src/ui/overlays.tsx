import * as Haptics from 'expo-haptics';
import { useEffect, useState, type ReactNode } from 'react';
import { KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { create } from 'zustand';
import { useSlow } from '@/lib/api';
import { Button, Icon, IconButton, Row, T } from './base';
import { Field } from './inputs';
import { gap, MAX_WIDTH, radius, useTheme } from './theme';

// iOS silently ignores a sheet opened while another is still sliding away, so
// opening waits for the last one to finish.
let closedAt = 0;
const CLOSING = 450;
function useTurn(open: boolean) {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    if (!open) return;
    const id = setTimeout(() => setReady(true), Platform.OS === 'ios' ? Math.max(0, closedAt + CLOSING - Date.now()) : 0);
    return () => {
      clearTimeout(id);
      closedAt = Date.now();
      setReady(false);
    };
  }, [open]);
  return open && ready;
}

/** A panel that slides up from the bottom, where thumbs are. */
export function Sheet({ open, onClose, title, children, footer }: { open: boolean; onClose: () => void; title: string; children: ReactNode; footer?: ReactNode }) {
  const { c } = useTheme();
  const inset = useSafeAreaInsets();
  const visible = useTurn(open);
  return (
    <Modal visible={visible} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent navigationBarTranslucent>
      <KeyboardAvoidingView behavior="padding" style={{ flex: 1, justifyContent: 'flex-end' }}>
        <Pressable accessibilityLabel="Close" onPress={onClose} style={{ position: 'absolute', top: 0, left: 0, right: 0, bottom: 0, backgroundColor: c.shade }} />
        <View accessibilityViewIsModal style={{ backgroundColor: c.card, borderTopLeftRadius: radius.l, borderTopRightRadius: radius.l, maxHeight: '88%', width: '100%', maxWidth: MAX_WIDTH, alignSelf: 'center', paddingBottom: inset.bottom + gap.s }}>
          <Row style={{ justifyContent: 'space-between', paddingLeft: gap.l, paddingRight: gap.xs, paddingTop: gap.s }}>
            <View accessibilityRole="header" style={{ flex: 1 }}><T kind="head">{title}</T></View>
            <IconButton icon="close" name="Close" onPress={onClose} />
          </Row>
          <ScrollView keyboardShouldPersistTaps="handled" style={{ flexGrow: 0 }} contentContainerStyle={{ padding: gap.l, paddingTop: gap.xs, gap: gap.l }}>{children}</ScrollView>
          {footer ? <View style={{ paddingHorizontal: gap.l, paddingTop: gap.s }}>{footer}</View> : null}
        </View>
      </KeyboardAvoidingView>
      {open ? <Toast /> : null}
    </Modal>
  );
}

// ── Short messages ──────────────────────────────────────────────────────────

const useToast = create<{ text: string; bad: boolean; n: number; gone: number }>(() => ({ text: '', bad: false, n: 0, gone: 0 }));
export const toast = (text: string, bad = false) => {
  const n = useToast.getState().n + 1;
  useToast.setState({ text, bad, n });
  setTimeout(() => useToast.setState((s) => ({ gone: Math.max(s.gone, n) })), bad ? 5000 : 2500);
  if (Platform.OS !== 'web') void Haptics.notificationAsync(bad ? Haptics.NotificationFeedbackType.Error : Haptics.NotificationFeedbackType.Success).catch(() => {});
};
function Toast() {
  const { c } = useTheme();
  const inset = useSafeAreaInsets();
  const t = useToast();
  const slow = useSlow((s) => s.n > 0);
  const fresh = t.n > t.gone;
  if (!fresh && !slow) return null;
  const bad = fresh && t.bad;
  return (
    <View pointerEvents="none" style={{ position: 'absolute', top: inset.top + gap.s, left: gap.l, right: gap.l, alignItems: 'center' }}>
      <View accessibilityLiveRegion="polite" accessibilityRole="alert" style={{ flexDirection: 'row', gap: gap.s, alignItems: 'center', backgroundColor: bad ? c.bad : c.brand, borderRadius: radius.s, paddingHorizontal: gap.l, paddingVertical: gap.m, maxWidth: 480 }}>
        <Icon name={bad ? 'alert-circle' : fresh ? 'checkmark-circle' : 'time-outline'} size={20} color={c.onBrand} />
        <T tone="onBrand" style={{ flexShrink: 1, fontWeight: '500' }}>{fresh ? t.text : 'Waiting for the server. If it was asleep, this can take a minute.'}</T>
      </View>
    </View>
  );
}
/** Runs an action, showing its error or success. Resolves true if it worked. */
export async function attempt(fn: () => Promise<unknown>, done?: string): Promise<boolean> {
  try {
    await fn();
    if (done) toast(done);
    return true;
  } catch (e) {
    toast(e instanceof Error ? e.message : 'Something went wrong', true);
    return false;
  }
}

// ── Confirmations ───────────────────────────────────────────────────────────

interface Ask { title: string; message?: string; confirm: string; danger?: boolean; reason?: 'required' | 'optional' }
const useAsk = create<{ q: (Ask & { done: (v: string | null) => void }) | null }>(() => ({ q: null }));
/** Asks before something important. Resolves to the reason typed (may be ''), or null if they backed out. */
export const ask = (q: Ask) => new Promise<string | null>((done) => {
  if (useAsk.getState().q) return done(null); // a second tap while already asking
  useAsk.setState({ q: { ...q, done } });
});

export function Overlays() {
  const q = useAsk((s) => s.q);
  const [reason, setReason] = useState('');
  const close = (v: string | null) => {
    q?.done(v);
    useAsk.setState({ q: null });
    setReason('');
  };
  return (
    <>
      <Sheet open={!!q} onClose={() => close(null)} title={q?.title ?? ''}>
        {q?.message ? <T tone="dim">{q.message}</T> : null}
        {q?.reason ? <Field label={q.reason === 'required' ? 'Reason' : 'Reason (optional)'} value={reason} onChange={setReason} autoFocus /> : null}
        <Row>
          <Button kind="quiet" title="Go back" onPress={() => close(null)} style={{ flex: 1 }} />
          <Button kind={q?.danger ? 'danger' : 'primary'} title={q?.confirm ?? ''} disabled={q?.reason === 'required' && !reason.trim()} onPress={() => close(reason.trim())} style={{ flex: 1 }} />
        </Row>
      </Sheet>
      <Toast />
    </>
  );
}
