import * as Linking from 'expo-linking';
import { useEffect, useState } from 'react';
import { Platform, View } from 'react-native';
import { request, send, useGet, useSave } from '@/lib/api';
import { chooseFolder, openFile, saveFile } from '@/lib/files';
import { when } from '@/lib/format';
import type { BackupJob, BackupStatus } from '@/lib/types';
import { Button, Card, Line, LinkText, Load, Screen, Section, T } from '@/ui/base';
import { Toggle } from '@/ui/inputs';
import { ask, attempt, toast } from '@/ui/overlays';
import { gap } from '@/ui/theme';

const size = (n: number) => (n < 1e6 ? `${Math.max(1, Math.round(n / 1e3))} KB` : `${(n / 1e6).toFixed(n < 1e7 ? 1 : 0)} MB`);
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** The server builds the backup in the background; this follows it to the end. */
async function make(to: 'phone' | 'drive', withFiles: boolean, onStep: (s: string) => void): Promise<BackupJob> {
  let j = await send<BackupJob>('POST', '/backups', { to, with_files: withFiles });
  let misses = 0;
  while (j.state === 'working') {
    onStep(j.step);
    await wait(1500);
    try {
      j = await getJob(j.id);
      misses = 0;
    } catch (e) {
      if (++misses >= 5) throw e; // a weak signal alone doesn't stop the backup
    }
  }
  if (j.state === 'failed') throw new Error(j.error);
  return j;
}
const getJob = async (id: string): Promise<BackupJob> => (await request(`/backups/${id}`)).json();

export default function Backup() {
  const q = useGet<BackupStatus>('/backups');
  const s = q.data;
  const [photos, setPhotos] = useState(true);
  const [busy, setBusy] = useState<'save' | 'share' | 'drive' | null>(null);
  const [step, setStep] = useState('');
  const [connecting, setConnecting] = useState(false);
  const auto = useSave((on: boolean) => send('PUT', '/backups/google', { automatic: on }));
  const disconnect = useSave(() => send('DELETE', '/backups/google'));

  // Google's page opens in the browser, so look for the result while it is open.
  const linked = !!s?.drive;
  useEffect(() => {
    if (!connecting || linked) return;
    const t = setInterval(() => void q.refetch(), 3000);
    const stop = setTimeout(() => setConnecting(false), 10 * 60_000);
    return () => { clearInterval(t); clearTimeout(stop); };
  }, [connecting, linked, q]);

  const run = async (what: 'save' | 'share' | 'drive') => {
    if (busy) return;
    setBusy(what);
    setStep('Starting');
    await attempt(async () => {
      const folder = what === 'save' ? await chooseFolder() : undefined;
      if (folder === null) return;
      const j = await make(what === 'drive' ? 'drive' : 'phone', photos, setStep);
      const missing = j.manifest?.missing_files.length ?? 0;
      if (what !== 'drive') {
        setStep('Downloading');
        const path = `/backups/${j.id}/file`;
        await (what === 'save' ? saveFile(path, j.name, folder) : openFile(path, j.name));
      }
      const done = what === 'drive' ? 'Saved to your Google Drive' : folder || Platform.OS === 'web' ? 'Backup saved' : '';
      if (missing) toast(`Backup made, but ${missing} older ${missing === 1 ? 'file was' : 'files were'} already lost from the server`, true);
      else if (done) toast(done);
    });
    setBusy(null);
    void q.refetch();
  };

  const connect = () => attempt(async () => {
    const { url } = await send<{ url: string }>('POST', '/backups/google/connect');
    setConnecting(true);
    await Linking.openURL(url);
  });
  const unlink = async () => {
    if (await ask({ title: 'Disconnect Google Drive?', message: 'Automatic backups stop. Copies already in your Drive stay there.', confirm: 'Disconnect', danger: true }) === null) return;
    setConnecting(false);
    await attempt(() => disconnect.run(), 'Google Drive disconnected');
  };

  return (
    <Screen title="Backup">
      <Load q={q}>
        {s ? (
          <>
            <Card>
              <Line k="Last backup">{s.last_at ? when(s.last_at) : 'Never'}</Line>
              {s.last_by ? <Line k="Made by">{s.last_by}</Line> : null}
              <Line k="Photos and receipts">{s.files ? `${s.files} (${size(s.file_bytes)})` : 'None yet'}</Line>
              {s.files_permanent ? null : <T kind="small" tone="bad">Photos and receipts are not stored permanently yet: the server loses them when it restarts. File storage still has to be set up on the server.</T>}
            </Card>

            <Card>
              <Toggle label="Include photos and receipts" value={photos} onChange={setPhotos} disabled={!!busy} hint="Everything else is always included: events, customers, items, payments, expenses, history and invoice PDFs" />
              {busy ? <T kind="small" tone="dim">{step}… Keep the app open.</T> : null}
            </Card>

            <Section title={Platform.OS === 'web' ? 'This computer' : 'This phone'}>
              <Card>
                <T tone="dim">{Platform.OS === 'android' ? 'Choose or create a folder to save in. Android does not allow the main Download folder itself, but a folder inside it is fine.' : Platform.OS === 'ios' ? 'Choose “Save to Files” in the list that opens.' : 'Downloads one ZIP file.'}</T>
                <Button title={Platform.OS === 'web' ? 'Save to this computer' : 'Save to this phone'} icon="download-outline" busy={busy === 'save'} disabled={!!busy} onPress={() => void run('save')} />
              </Card>
            </Section>

            <Section title="Google Drive" action={s.drive ? <LinkText onPress={() => void unlink()}>Disconnect</LinkText> : undefined}>
              <Card>
                {s.drive ? (
                  <View style={{ gap: gap.m }}>
                    <Line k="Account">{s.drive.email}</Line>
                    <Line k="Last copy">{s.drive.last_at ? when(s.drive.last_at) : 'None yet'}</Line>
                    {s.drive.last_error ? <T kind="small" tone="bad">{s.drive.last_error}</T> : null}
                    <Button title="Back up to Google Drive now" icon="cloud-upload-outline" busy={busy === 'drive'} disabled={!!busy} onPress={() => void run('drive')} />
                    <Toggle label="Back up automatically" value={s.drive.automatic} disabled={auto.busy} onChange={(v) => void attempt(() => auto.run(v))} hint="Data and invoices every day, photos too once a week. Keeps the newest 14 daily and 4 weekly copies; older ones go to your Drive’s bin." />
                  </View>
                ) : s.drive_available ? (
                  <>
                    <T tone="dim">Connect your own Google account once. Backups then go straight to your Drive, by themselves every day. The app can only see files it made, nothing else in your Drive.</T>
                    <Button title={connecting ? 'Waiting for Google…' : 'Connect Google Drive'} icon="logo-google" onPress={() => void connect()} />
                  </>
                ) : (
                  <>
                    <T tone="dim">{Platform.OS === 'web' ? 'Save the backup, then upload it to your Google Drive.' : 'Choose “Drive” in the list that opens. The Google Drive app must be installed on this phone.'}</T>
                    {Platform.OS === 'web' ? null : <Button title="Send to Google Drive" icon="cloud-upload-outline" busy={busy === 'share'} disabled={!!busy} onPress={() => void run('share')} />}
                  </>
                )}
              </Card>
            </Section>

            <T kind="small" tone="dim">A backup is a ZIP file. Invoices open as PDFs and lists open in Excel on any computer. It holds customer details and all your figures, so keep it private. Passwords are not included.</T>
          </>
        ) : null}
      </Load>
    </Screen>
  );
}
