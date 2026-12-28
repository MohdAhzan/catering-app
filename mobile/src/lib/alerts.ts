// Reminders shown by the phone itself. The server decides what is worth a
// reminder; this keeps the phone's own list the same as the server's, so they
// arrive on time without a connection, a push service or an account anywhere.
import type * as Lib from 'expo-notifications';
import { Linking, Platform } from 'react-native';
import { create } from 'zustand';
import type { Alert } from './types';

type Status = 'checking' | 'on' | 'off' | 'blocked' | 'unsupported';
export const useAlerts = create<{ status: Status }>(() => ({ status: 'checking' }));

let loaded: typeof Lib | null | undefined;
function lib(): typeof Lib | null {
  if (loaded !== undefined) return loaded;
  loaded = null;
  if (Platform.OS !== 'web') {
    try {
      // eslint-disable-next-line @typescript-eslint/no-require-imports
      loaded = require('expo-notifications') as typeof Lib;
      loaded.setNotificationHandler({ handleNotification: async () => ({ shouldShowBanner: true, shouldShowList: true, shouldPlaySound: true, shouldSetBadge: false }) });
    } catch { /* an older build of the app without it */ }
  }
  return loaded;
}

const CHANNEL = 'reminders';

function read(n: typeof Lib, p: Lib.NotificationPermissionsStatus): Status {
  if (p.granted || p.ios?.status === n.IosAuthorizationStatus.PROVISIONAL) return 'on';
  return p.canAskAgain ? 'off' : 'blocked';
}

export async function checkAlerts() {
  const n = lib();
  useAlerts.setState({ status: n ? read(n, await n.getPermissionsAsync()) : 'unsupported' });
}

/** Asks for permission, or opens the phone's settings once it can't be asked again. */
export async function allowAlerts() {
  const n = lib();
  if (!n) return;
  if (useAlerts.getState().status === 'blocked') return void Linking.openSettings();
  // Android shows no question until there is a channel.
  if (Platform.OS === 'android') await n.setNotificationChannelAsync(CHANNEL, { name: 'Reminders', importance: n.AndroidImportance.HIGH });
  useAlerts.setState({ status: read(n, await n.requestPermissionsAsync()) });
}

let wanted: Alert[] | null = null;
let working: Promise<void> | null = null;
let done = '';

/** Makes the phone's list exactly this one. Calls made meanwhile are combined. */
export function syncAlerts(list: Alert[]): Promise<void> {
  wanted = list;
  working ??= (async () => {
    const n = lib();
    while (n && wanted) {
      const next = wanted;
      wanted = null;
      const key = JSON.stringify(next);
      if (key === done) continue;
      done = ''; // if this stops half-way, the next call starts over
      await n.cancelAllScheduledNotificationsAsync();
      if (Platform.OS === 'android' && next.length) await n.setNotificationChannelAsync(CHANNEL, { name: 'Reminders', importance: n.AndroidImportance.HIGH });
      for (const a of next) {
        const date = new Date(a.at);
        if (date.getTime() <= Date.now()) continue;
        await n.scheduleNotificationAsync({
          identifier: a.key,
          content: { title: a.title, body: a.body, sound: true, data: { url: a.event_id ? `/event/${a.event_id}` : a.kind === 'bill' ? '/business-expenses' : '/reminders' } },
          trigger: { type: n.SchedulableTriggerInputTypes.DATE, date, channelId: CHANNEL },
        });
      }
      done = key;
    }
  })().catch(() => {}).finally(() => { working = null; });
  return working;
}

/** Calls open with the page a tapped reminder is about. Returns how to stop. */
export function onAlertTap(open: (url: string) => void): () => void {
  const n = lib();
  if (!n) return () => {};
  const go = (r: Lib.NotificationResponse | null) => {
    const url = r?.notification.request.content.data?.url;
    if (typeof url !== 'string') return;
    n.clearLastNotificationResponse();
    open(url);
  };
  go(n.getLastNotificationResponse()); // the tap that started the app
  const sub = n.addNotificationResponseReceivedListener(go);
  return () => sub.remove();
}
