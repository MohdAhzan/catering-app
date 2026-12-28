import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import { ImageManipulator, SaveFormat } from 'expo-image-manipulator';
import * as ImagePicker from 'expo-image-picker';
import * as Sharing from 'expo-sharing';
import { Platform } from 'react-native';
import { fileSource, request } from './api';
import type { Attachment } from './types';

/**
 * Downloads a private file, then opens the phone's share sheet (save, print,
 * WhatsApp…) or, with "view", just shows it.
 */
export async function openFile(path: string, name: string, how: 'share' | 'view' = 'share') {
  if (Platform.OS === 'web') {
    const blob = await (await request(path)).blob();
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
    return;
  }
  const file = await fetchFile(path, name);
  if (how === 'view') {
    try {
      return await file.preview({ title: name });
    } catch { /* no viewer for this type: offer to share it instead */ }
  }
  await Sharing.shareAsync(file.uri);
}

/** Downloads a private file into the app's own temporary folder. */
async function fetchFile(path: string, name: string): Promise<File> {
  await request('/me'); // renews an expired sign-in before the native download
  const { uri, headers } = await fileSource(path);
  const dir = new Directory(Paths.cache, 'shared');
  dir.create({ idempotent: true, intermediates: true });
  const target = new File(dir, name.replace(/[^\w.\- ]/g, '_'));
  if (target.exists) target.delete();
  return File.downloadFileAsync(uri, target, { headers });
}

/**
 * Lets the person choose a folder on an Android phone. Undefined where there is
 * no such chooser (iPhone, browser); null if they backed out.
 */
export async function chooseFolder(): Promise<Directory | null | undefined> {
  if (Platform.OS !== 'android') return undefined;
  try {
    return await Directory.pickDirectoryAsync();
  } catch {
    return null;
  }
}

/** Saves a private file into a chosen folder, or offers the ways this device has. */
export async function saveFile(path: string, name: string, folder?: Directory) {
  if (!folder) return openFile(path, name);
  const file = await fetchFile(path, name);
  try {
    await file.copy(folder);
    if (!folder.list().some((x) => x.name === file.name)) throw new Error('The backup could not be saved in that folder. Try another one.');
  } finally {
    file.delete(); // no second copy of the business left in the app
  }
}

export interface Picked { uri: string; name: string; type: string; file?: Blob }

export async function pick(from: 'camera' | 'photos' | 'files'): Promise<Picked | null> {
  if (from === 'files') {
    const r = await DocumentPicker.getDocumentAsync({ type: ['application/pdf', 'image/*'], copyToCacheDirectory: true });
    const a = r.assets?.[0];
    if (!a) return null;
    if (a.mimeType?.startsWith('image/')) return photo(a.uri, a.name, a.file);
    return { uri: a.uri, name: a.name, type: a.mimeType ?? 'application/pdf', file: a.file };
  }
  if (from === 'camera' && !(await ImagePicker.requestCameraPermissionsAsync()).granted) {
    throw new Error('Allow camera access in your phone settings to take receipt photos.');
  }
  const opts = { mediaTypes: ['images' as const], quality: 1 };
  const r = from === 'camera' ? await ImagePicker.launchCameraAsync(opts) : await ImagePicker.launchImageLibraryAsync(opts);
  const a = r.assets?.[0];
  return a ? photo(a.uri, a.fileName ?? 'receipt.jpg', a.file) : null;
}

const MAX_SIDE = 2000; // still readable, a few hundred KB

/** Saves a photo as a reasonably small JPEG. iPhones hand over HEIC, which the server and browsers don't accept. */
async function photo(uri: string, name: string, file?: Blob): Promise<Picked> {
  if (Platform.OS === 'web') return { uri, name, type: file?.type ?? 'image/jpeg', file };
  let image = await ImageManipulator.manipulate(uri).renderAsync();
  if (Math.max(image.width, image.height) > MAX_SIDE) {
    image = await ImageManipulator.manipulate(image).resize(image.width > image.height ? { width: MAX_SIDE } : { height: MAX_SIDE }).renderAsync();
  }
  const out = await image.saveAsync({ format: SaveFormat.JPEG, compress: 0.7 });
  return { uri: out.uri, name: name.replace(/\.\w+$/, '') + '.jpg', type: 'image/jpeg' };
}

export async function upload(kind: 'expense' | 'payment' | 'event', id: string, f: Picked): Promise<Attachment> {
  const form = new FormData();
  form.append('entity_type', kind);
  form.append('entity_id', id);
  form.append('filename', f.name); // the phone's encoder garbles spaces and accents in the file part
  if (Platform.OS === 'web') form.append('file', f.file ?? (await (await fetch(f.uri)).blob()), f.name);
  // Expo's fetch takes anything with bytes(), and no longer React Native's {uri} form.
  else form.append('file', { name: f.name, type: f.type, bytes: () => new File(f.uri).bytes() } as unknown as Blob);
  return (await request('/files', { method: 'POST', body: form })).json();
}

/** Sends a picture as the company logo. PNG keeps a see-through background. */
export async function uploadLogo(a: ImagePicker.ImagePickerAsset) {
  const form = new FormData();
  if (Platform.OS === 'web') form.append('file', a.file ?? (await (await fetch(a.uri)).blob()), 'logo.png');
  else {
    const SIDE = 800;
    let image = await ImageManipulator.manipulate(a.uri).renderAsync();
    if (Math.max(image.width, image.height) > SIDE) image = await ImageManipulator.manipulate(image).resize(image.width > image.height ? { width: SIDE } : { height: SIDE }).renderAsync();
    const out = await image.saveAsync({ format: SaveFormat.PNG });
    form.append('file', { name: 'logo.png', type: 'image/png', bytes: () => new File(out.uri).bytes() } as unknown as Blob);
  }
  await request('/settings/logo', { method: 'POST', body: form });
}
