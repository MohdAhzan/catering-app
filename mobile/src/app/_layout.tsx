import { focusManager, QueryClientProvider } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { useCallback, useEffect, useState } from 'react';
import { ActivityIndicator, AppState, View } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { queryClient, restore, useSession } from '@/lib/api';
import { Button, Empty } from '@/ui/base';
import { Overlays } from '@/ui/overlays';
import { checkAlerts, syncAlerts } from '@/lib/alerts';
import { loadChartLook, loadMode, useTheme } from '@/ui/theme';

export default function Layout() {
  const { c, isDark } = useTheme();
  const { ready, user } = useSession();
  const [offline, setOffline] = useState(false);
  const start = useCallback(async () => {
    setOffline(false);
    setOffline(!(await restore()));
  }, []);
  useEffect(() => {
    void loadChartLook();
    void checkAlerts();
    void loadMode().then(start);
    // Coming back to the app refreshes whatever is on screen.
    const sub = AppState.addEventListener('change', (s) => {
      focusManager.setFocused(s === 'active');
      if (s === 'active') void checkAlerts(); // it may have been changed in the phone's settings
    });
    return () => sub.remove();
  }, [start]);
  // A signed-out phone must not go on showing the business's events.
  useEffect(() => { if (ready && !user) void syncAlerts([]); }, [ready, user]);

  return (
    <QueryClientProvider client={queryClient}>
      <SafeAreaProvider>
        <StatusBar style={isDark ? 'light' : 'dark'} />
        {!ready ? (
          <View style={{ flex: 1, justifyContent: 'center', backgroundColor: c.bg }}>
            {offline ? <Empty icon="cloud-offline-outline" title="Can't reach the server" body="Check your internet connection. You're still signed in." action={<Button title="Try again" onPress={() => void start()} />} />
              : <ActivityIndicator color={c.brand} />}
          </View>
        ) : (
          <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: c.bg } }}>
            <Stack.Protected guard={!!user}><Stack.Screen name="(app)" /></Stack.Protected>
            <Stack.Protected guard={!user}><Stack.Screen name="login" options={{ title: 'Sign in' }} /></Stack.Protected>
          </Stack>
        )}
        <Overlays />
      </SafeAreaProvider>
    </QueryClientProvider>
  );
}
