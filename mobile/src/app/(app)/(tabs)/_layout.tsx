import { router, Tabs } from 'expo-router';
import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { quickActions, useAllowed } from '@/features';
import { useSession } from '@/lib/api';
import { Icon, Item, type IconName } from '@/ui/base';
import { Sheet } from '@/ui/overlays';
import { gap, useTheme } from '@/ui/theme';

export default function TabsLayout() {
  const { c } = useTheme();
  const inset = useSafeAreaInsets();
  const can = useSession((s) => s.can);
  const actions = useAllowed()(quickActions);
  const [open, setOpen] = useState(false);
  const icon = (on: IconName, off: IconName) =>
    function TabIcon({ focused, color }: { focused: boolean; color: unknown }) { return <Icon name={focused ? on : off} color={color as string} size={24} />; };
  const reports = can('reports.view', 'events.view_all', 'events.view_financials');
  return (
    <>
      <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: c.brand, tabBarInactiveTintColor: c.dim, tabBarHideOnKeyboard: true, tabBarStyle: { backgroundColor: c.card, borderTopColor: c.line, height: 62 + inset.bottom, paddingTop: 4 }, tabBarLabelStyle: { fontSize: 11.5, fontWeight: '500' }, sceneStyle: { backgroundColor: c.bg } }}>
        <Tabs.Screen name="index" options={{ title: 'Home', tabBarIcon: icon('home', 'home-outline') }} />
        <Tabs.Screen name="events" options={{ title: 'Events', tabBarIcon: icon('calendar', 'calendar-outline') }} />
        <Tabs.Screen name="add" options={{
          title: 'Add', href: actions.length ? undefined : null,
          tabBarButton: () => (
            <View style={{ flex: 1, alignItems: 'center', justifyContent: 'center' }}>
              <Pressable accessibilityRole="button" accessibilityLabel="Add something" onPress={() => setOpen(true)}
                style={({ pressed }) => ({ width: 52, height: 44, borderRadius: 16, backgroundColor: c.action, alignItems: 'center', justifyContent: 'center', opacity: pressed ? 0.8 : 1 })}>
                <Icon name="add" size={28} color={c.onAction} />
              </Pressable>
            </View>
          ),
        }} />
        <Tabs.Screen name="reports" options={{ title: 'Reports', href: reports ? undefined : null, tabBarIcon: icon('bar-chart', 'bar-chart-outline') }} />
        <Tabs.Screen name="expenses" options={{ title: 'Expenses', href: !reports && can('expenses.view') ? undefined : null, tabBarIcon: icon('receipt', 'receipt-outline') }} />
        <Tabs.Screen name="more" options={{ title: 'More', tabBarIcon: icon('grid', 'grid-outline') }} />
      </Tabs>
      <Sheet open={open} onClose={() => setOpen(false)} title="Add">
        <View style={{ marginHorizontal: -gap.l }}>
          {actions.map((a, i) => <Item key={a.href} icon={a.icon} title={a.title} sub={a.sub} last={i === actions.length - 1} onPress={() => { setOpen(false); router.push(a.href as never); }} />)}
        </View>
      </Sheet>
    </>
  );
}
