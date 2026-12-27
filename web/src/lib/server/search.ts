import type { RequestEvent } from '@sveltejs/kit';
import type { paths } from '#lib/api/schema.d.ts';
import { grouped } from '#lib/tags.ts';
import { api, attempt, type SearchItem } from './api.ts';
import { cards } from './cards.ts';
import { tags, type Tag } from './tags.ts';

type Query = NonNullable<paths['/v1/search']['get']['parameters']['query']>;
type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress' | 'url' | 'setHeaders'>;
export type Counts = Record<'loader' | 'game_version' | 'side' | 'category', Record<string, number>>;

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
	// Without scripts both sides of a filter can be on. What somebody wants counts more.
	const none = (name: string, wanted: string[]) => many(name).filter((value) => !wanted.includes(value));
	const [loader, category] = [many('loader'), many('category')];
	return {
		...{ q: one('q'), type: one('type'), sort: one('sort') },
		...{ game_version: many('game_version'), side: many('side') },
		...{ loader, not_loader: none('not_loader', loader) },
		...{ category, not_category: none('not_category', category) },
		// A pasted link to a project is as good as its name.
		depends_on: one('depends_on').replace(/^.*\/projects\/([\w-]+).*$/, '$1')
	};
}
export type Filters = ReturnType<typeof read>;

/** The chosen categories under each heading: any of one heading, but something of every heading. */
export const sets = (category: string[], known: Pick<Tag, 'id' | 'heading'>[]) =>
	grouped(category.map((id) => ({ id, heading: known.find((tag) => tag.id === id)?.heading ?? '' }))).map(
		([heading, list]) => ({ heading, ids: list.map(({ id }) => id) })
	);

/** One stretch of the results; `next` is the cursor of the one after it. */
export async function find(event: Event, counting = false) {
	const filters = read(event.url.searchParams);
	const cursor = event.url.searchParams.get('cursor') ?? '';
	let [items, total, next]: [SearchItem[], number | null, string | null] = [[], null, null];
	let problem: { code?: string; detail?: string } | null = null;
	let counts: Counts | null = null;
	const known = filters.category.length ? await tags(event, 'category') : [];
	const asked = sets(filters.category, known);
	const { depends_on, ...plain } = filters;
	try {
		const needed = depends_on
			? await attempt(api(event).GET('/v1/projects/{slug}', { params: { path: { slug: depends_on } } }))
			: undefined;
		const given: Query = Object.fromEntries(
			Object.entries({
				// The lists below say it.
				...{ ...plain, category: [], cursor },
				categories: asked.map(({ ids }) => ids.join(',')),
				depends_on: needed?.data ? [needed.data.id] : []
			}).filter(([, value]) => value.length)
		);
		if (needed?.problem) {
			problem =
				needed.problem.status === 404
					? { code: 'invalid_depends_on', detail: `There is no project called “${depends_on}”.` }
					: needed.problem;
		} else {
			// The API checks these values, and says which one is wrong.
			const { data, error } = await api(event).GET('/v1/search', {
				params: { query: { ...given, ...(counting && { facets: true }) } }
			});
			if (data) {
				[items, total, next] = [data.items, data.total ?? null, data.next_cursor ?? null];
				if (data.facets) {
					const [others = {}, ...own] = data.facets.category;
					const category = { ...others };
					// What a heading has chosen does not narrow the other categories under it.
					for (const tag of known) {
						const n = asked.findIndex(({ heading }) => heading === tag.heading);
						if (n >= 0) category[tag.id] = own[n]?.[tag.id] ?? 0;
					}
					counts = { ...data.facets, category };
				}
			} else problem = error && error.status !== 503 ? error : unavailable;
		}
	} catch (cause) {
		console.error('search unavailable', cause);
		problem = unavailable;
	}
	if (problem) event.setHeaders({ 'cache-control': 'no-store' });
	return { filters, cursor, items: await cards(event, items), total, next, problem, counts };
}
