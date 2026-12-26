import { Stack } from 'expo-router';
import { useTheme } from '@/ui/theme';

// Everything in this folder needs a signed-in user; the parent layout enforces
// it for the whole group, so a new page here can't be left open by accident.
export const unstable_settings = { initialRouteName: '(tabs)' };

export default function AppLayout() {
  const { c } = useTheme();
  return (
    <Stack screenOptions={{
      headerStyle: { backgroundColor: c.bg }, headerTintColor: c.brand, headerTitleStyle: { color: c.text, fontWeight: '600' }, headerShadowVisible: false,
      headerBackButtonDisplayMode: 'minimal', contentStyle: { backgroundColor: c.bg },
    }}>
      <Stack.Screen name="(tabs)" options={{ headerShown: false, title: 'Home' }} />
    </Stack>
  );
}
