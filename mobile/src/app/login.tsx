import { useState } from 'react';
import { KeyboardAvoidingView, ScrollView, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { login } from '@/lib/api';
import { Button, Icon, T } from '@/ui/base';
import { Field } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { gap, radius, useTheme } from '@/ui/theme';

export default function Login() {
  const { c } = useTheme();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const go = async () => {
    setBusy(true);
    await attempt(() => login(email, password));
    setBusy(false);
  };
  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: c.bg }}>
      <KeyboardAvoidingView behavior="padding" style={{ flex: 1 }}>
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ flexGrow: 1, justifyContent: 'center', padding: gap.xl, gap: gap.xl, width: '100%', maxWidth: 440, alignSelf: 'center' }}>
          <View style={{ width: 60, height: 60, borderRadius: radius.m, backgroundColor: c.brand, alignItems: 'center', justifyContent: 'center' }}><Icon name="restaurant" size={30} color={c.onBrand} /></View>
          <View style={{ gap: gap.xs }}>
            <T kind="title">Catering Manager</T>
            <T tone="dim">Sign in with the account your partner or admin gave you.</T>
          </View>
          <View style={{ gap: gap.l }}>
            <Field label="Email" value={email} onChange={setEmail} keyboard="email-address" complete="email" />
            <Field label="Password" value={password} onChange={setPassword} secure complete="current-password" />
            <Button title="Sign in" busy={busy} disabled={!email || !password} onPress={() => void go()} />
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}
