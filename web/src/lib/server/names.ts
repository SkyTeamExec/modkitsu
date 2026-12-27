import type { RequestEvent } from '@sveltejs/kit';
import { api } from '#lib/server/api.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress'>;

type Answer<T> = { data?: T; response: Response };

/**
 * Looks up each id once. An id that is gone maps to null; what cannot be found just now is left
 * out: a list must still open.
 */
async function byId<T>(ids: (string | null)[], find: (id: string) => Promise<Answer<T>>) {
	const found = await Promise.all(
		[...new Set(ids)].map(async (id) => {
			const answer = id ? await find(id).catch(() => null) : null;
			if (answer?.data) return [[id!, answer.data]] as const;
			return answer?.response.status === 404 ? ([[id!, null]] as const) : [];
		})
	);
	return Object.fromEntries(found.flat()) as Record<string, T | null | undefined>;
}

/** What to call the person or project of `id`; no id at all means it was erased. */
export function named<T>(
	found: Record<string, T | null | undefined>,
	id: string | null,
	name: (value: T) => string,
	deleted: string
): string {
	const value = id ? found[id] : null;
	return value ? name(value) : value === null ? deleted : 'Could not load';
}

export const people = (event: Event, ids: (string | null)[]) =>
	byId(ids, (user) => api(event).GET('/v1/users/{user}', { params: { path: { user } } }));

export const projects = (event: Event, ids: string[]) =>
	byId(ids, async (slug) => {
		const { data, response } = await api(event).GET('/v1/projects/{slug}', { params: { path: { slug } } });
		return { data: data && { slug: data.slug, title: data.title }, response };
	});

/** Whole projects by id, drafts and hidden ones too if the viewer may see them. */
export const wholeProjects = (event: Event, ids: string[]) =>
	byId(ids, (slug) => api(event).GET('/v1/projects/{slug}', { params: { path: { slug } } }));
