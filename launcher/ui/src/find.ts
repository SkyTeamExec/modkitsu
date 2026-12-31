// What the quick search (Ctrl+K) offers of projects: from every site, as Discover does.
import type { Entry } from '#web/lib/components/Quick.svelte';
import { api } from './api.ts';
import { SITES } from './words.ts';

export async function find(words: string): Promise<(Entry & { note: string })[]> {
	const query = { words, source: null, kind: null, game: null, loaders: [], categories: [] };
	const found = await api
		.search({ query: { ...query, sort: 'relevance', page: 1, after: '' } })
		.catch(() => undefined);
	return (found?.items ?? []).slice(0, 6).map((p) => ({
		href: `/projects/${p.source === 'modkitsu' ? '' : `${p.source}:`}${p.id}`,
		label: p.title,
		icon: p.kind ?? 'mod',
		note: SITES[p.source]
	}));
}
