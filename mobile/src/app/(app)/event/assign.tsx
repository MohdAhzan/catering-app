import { useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { send, useGet, useSave } from '@/lib/api';
import type { EventView } from '@/lib/types';
import { Button, Card, goBack, Icon, Item, Load, Screen, T } from '@/ui/base';
import { Field } from '@/ui/inputs';
import { attempt } from '@/ui/overlays';
import { useTheme } from '@/ui/theme';
import { View } from 'react-native';

interface Assignable { id: string; name: string; role: string; open_events: number }

export default function Assign() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { c } = useTheme();
  const e = useGet<EventView>(`/events/${id}`).data;
  const q = useGet<Assignable[]>('/users/assignable');
  const [edited, setOn] = useState<string[] | null>(null);
  const on = edited ?? e?.managers.map((m) => m.id) ?? null; // starts from who is on it now
  const [reason, setReason] = useState('');
  const save = useSave(() => send('POST', `/events/${id}/assign`, { user_ids: on, reason }));
  const people = q.data ?? [];
  return (
    <Screen title="Event manager" footer={<Button title="Save" busy={save.busy} disabled={!on} onPress={() => void attempt(async () => { await save.run(); goBack(); }, 'Event manager saved')} />}>
      <T tone="dim">Event managers with limited access see only the events chosen for them. Removing someone ends their access to this event straight away.</T>
      <Load q={q}>
        <Card flush>
          {people.map((p, i) => {
            const yes = on?.includes(p.id);
            return <Item key={p.id} title={p.name} last={i === people.length - 1} sub={`${p.role} · ${p.open_events ? `${p.open_events} open ${p.open_events === 1 ? 'event' : 'events'}` : 'free'}`}
              right={yes ? <Icon name="checkmark-circle" color={c.brand} size={26} /> : <View style={{ width: 24, height: 24, borderRadius: 12, borderWidth: 2, borderColor: c.line }} />}
              onPress={() => setOn(yes ? on!.filter((x) => x !== p.id) : [...(on ?? []), p.id])} />;
          })}
        </Card>
      </Load>
      <Field label="Reason (optional)" value={reason} onChange={setReason} />
    </Screen>
  );
}
