import type { RequestEvent } from '@sveltejs/kit';
import { api, type SearchItem } from './api.ts';
import { listed } from './projects.ts';

const unavailable = {
	code: 'unavailable',
	detail: 'Search is not answering right now. Try again in a few minutes.'
};

/** The filters in the address. Of some, any number can be chosen. */
export function read(params: URLSearchParams) {
	const one = (name: string) => params.get(name)?.trim() ?? '';
	const many = (name: string) => [
		...new Set(
			params
				.getAll(name)
				.map((value) => value.trim())
				.filter(Boolean)
		)
	];
	return {
		...{ q: one('q'), type: one('type'), sort: one('sort') },
		...{ game_version: many('game_version'), loader: many('loader'), side: many('side') },
		category: many('category')
	};
}
export type Filters = ReturnType<typeof read>;

/** One stretch of the results; `next` is the cursor of the one after it. */
export async function find(event: Pick<RequestEvent, 'cookies' | 'getClientAddress' | 'url' | 'setHeaders'>) {
	const filters = read(event.url.searchParams);
	const cursor = event.url.searchParams.get('cursor') ?? '';
	let [items, total, next]: [SearchItem[], number | null, string | null] = [[], null, null];
	let problem: { code?: string; detail?: string } | null = null;
	try {
		const given = Object.fromEntries(
			Object.entries({ ...filters, cursor }).filter(([, value]) => value.length)
		);
		// The API checks these values, and says which one is wrong.
		const { data, error } = await api(event).GET('/v1/search', { params: { query: given } });
		if (data) [items, total, next] = [data.items, data.total ?? null, data.next_cursor ?? null];
		else problem = error && error.status !== 503 ? error : unavailable;
	} catch (cause) {
		console.error('search unavailable', cause);
		problem = unavailable;
	}
	if (problem) event.setHeaders({ 'cache-control': 'no-store' });
	return { filters, cursor, items: items.map(listed), total, next, problem };
}
