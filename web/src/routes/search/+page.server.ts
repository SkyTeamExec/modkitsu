import { api, type SearchItem } from '#lib/server/api.ts';
import { listed } from '#lib/server/projects.ts';

const names = ['q', 'type', 'game_version', 'loader', 'side', 'sort', 'cursor'] as const;
const unavailable = {
	code: 'unavailable',
	detail: 'Search is not answering right now. Try again in a few minutes.'
};

export async function load(event) {
	const query = Object.fromEntries(
		names.map((name) => [name, event.url.searchParams.get(name)?.trim() ?? ''])
	);
	const filters = query as Record<(typeof names)[number], string>;
	let items: SearchItem[] = [];
	let next: string | null = null;
	let problem: { code?: string; detail?: string } | null = null;
	try {
		const given = Object.fromEntries(Object.entries(query).filter(([, value]) => value));
		// The API checks these values, and says which one is wrong.
		const { data, error } = await api(event).GET('/v1/search', { params: { query: given } });
		if (data) ({ items, next_cursor: next } = data);
		else problem = error && error.status !== 503 ? error : unavailable;
	} catch (cause) {
		console.error('search unavailable', cause);
		problem = unavailable;
	}
	if (problem) event.setHeaders({ 'cache-control': 'no-store' });
	return { filters, items: items.map(listed), next, problem };
}
