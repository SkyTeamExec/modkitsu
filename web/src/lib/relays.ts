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

type Sorted = Relay & {
	enrolled?: boolean;
	version?: string;
	nodes?: number;
	players?: number;
	peers?: unknown[];
	figures?: {
		cpu_percent?: number;
		latency_ms?: number;
		memory_mb?: number;
		memory_total_mb?: number;
	} | null;
};
/** What each column of the table sorts by. */
const keys: Record<string, (r: Sorted) => string | number | undefined> = {
	Name: (r) => r.name,
	Status: (r) => (r.online ? 0 : 1),
	Version: (r) => r.version || undefined,
	Processor: (r) => r.figures?.cpu_percent,
	Memory: (r) =>
		r.figures?.memory_total_mb ? (r.figures.memory_mb ?? 0) / r.figures.memory_total_mb : undefined,
	Latency: (r) => r.figures?.latency_ms,
	'Other relays': (r) => r.peers?.length,
	Nodes: (r) => r.nodes,
	Players: (r) => r.players
};
/** By a column; equal ones by name, and those that say nothing there come last either way. */
export function ordered<R extends Sorted>(relays: R[], by: string, down: boolean): R[] {
	const key = keys[by];
	if (!key) return relays;
	return [...relays].sort((a, b) => {
		const [x, y] = [key(a), key(b)];
		if (x === undefined || y === undefined) return Number(x === undefined) - Number(y === undefined);
		const apart = typeof x === 'string' ? x.localeCompare(String(y), 'en', { numeric: true }) : x - Number(y);
		return (down ? -apart : apart) || a.name.localeCompare(b.name);
	});
}
