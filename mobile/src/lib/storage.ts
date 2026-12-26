import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

// The phone's keychain / keystore. The browser build, used for development,
// has no such thing and falls back to localStorage.
export const storage = {
  get: async (k: string) => (Platform.OS === 'web' ? localStorage.getItem(k) : SecureStore.getItemAsync(k)),
  set: async (k: string, v: string) => (Platform.OS === 'web' ? localStorage.setItem(k, v) : SecureStore.setItemAsync(k, v)),
  remove: async (k: string) => (Platform.OS === 'web' ? localStorage.removeItem(k) : SecureStore.deleteItemAsync(k)),
};
