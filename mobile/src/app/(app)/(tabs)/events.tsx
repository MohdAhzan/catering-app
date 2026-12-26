import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { qs, useList } from '@/lib/api';
import type { EventView } from '@/lib/types';
import { Button, Empty, IconButton, ListScreen } from '@/ui/base';
import { Chips, Search, useDebounced } from '@/ui/inputs';
import { EventRow, useCan } from '@/ui/shared';

const views = [['upcoming', 'Upcoming'], ['past', 'To complete'], ['inquiry', 'Enquiries'], ['completed', 'Completed'], ['cancelled', 'Cancelled'], ['all', 'All']] as const;
type View = (typeof views)[number][0];
const filters: Record<View, object> = {
  upcoming: { when: 'upcoming', sort: 'date', status: 'confirmed,in_progress' },
  past: { when: 'past', sort: 'date', status: 'confirmed,in_progress' },
  inquiry: { sort: 'date', status: 'inquiry,quotation_pending' },
  completed: { status: 'completed' }, cancelled: { status: 'cancelled' }, all: {},
};

export default function Events() {
  const can = useCan();
  const { when, at = '' } = useLocalSearchParams<{ when?: string; at?: string }>();
  // A link here (`at` makes each tap new) wins over the filter chosen before it.
  const [chosen, setChosen] = useState<{ at: string; view: View }>();
  const view: View = chosen?.at === at ? chosen.view : when === 'past' ? 'past' : 'upcoming';
  const setView = (v: View) => setChosen({ at, view: v });
  const [text, setText] = useState('');
  const search = useDebounced(text);
  const q = useList<EventView>('/events' + qs({ ...(search ? {} : filters[view]), search }));
  const add = () => router.push('/event-form');
  return (
    <ListScreen tab title="Events" q={q} id={(e) => e.id} row={(e, last) => <EventRow e={e} last={last} />}
      right={can('events.create') ? <IconButton icon="add" name="New event" onPress={add} /> : null}
      top={<><Search value={text} onChange={setText} placeholder="Event, customer, place or phone" />{text ? null : <Chips options={views} value={view} onChange={setView} />}</>}
      empty={search ? <Empty icon="search" title={`Nothing found for “${search}”`} />
        : <Empty icon="calendar-outline" title="No events here" action={view === 'upcoming' && can('events.create') ? <Button title="New event" onPress={add} /> : undefined} />} />
  );
}
