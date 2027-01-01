import { country } from './payouts.ts';

type Relay = { name: string; country: string; online: boolean; address: string };

/** The relays whose name, country or address holds the words, and that are in the state asked for. */
export function matching<R extends Relay>(relays: R[], words: string, state: 'all' | 'online' | 'offline') {
	const wanted = words.trim().toLowerCase();
	return relays.filter(
		(r) =>
			(state === 'all' || r.online === (state === 'online')) &&
			`${r.name} ${r.country && country(r.country)} ${r.address}`.toLowerCase().includes(wanted)
	);
}
