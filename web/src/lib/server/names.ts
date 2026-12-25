import type { RequestEvent } from '@sveltejs/kit';
import { api } from '#lib/server/api.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress'>;

/** Looks up each id once. What cannot be found, or not now, is left out: a list must still open. */
async function byId<T>(ids: (string | null)[], find: (id: string) => Promise<{ data?: T }>) {
	const found = await Promise.all(
		[...new Set(ids)].map(async (id) => {
			const data = id ? (await find(id).catch(() => null))?.data : undefined;
			return data ? ([[id, data]] as const) : [];
		})
	);
	return Object.fromEntries(found.flat()) as Record<string, T | undefined>;
}

export const people = (event: Event, ids: (string | null)[]) =>
	byId(ids, (user) => api(event).GET('/v1/users/{user}', { params: { path: { user } } }));

export const projects = (event: Event, ids: string[]) =>
	byId(ids, async (slug) => {
		const { data } = await api(event).GET('/v1/projects/{slug}', { params: { path: { slug } } });
		return { data: data && { slug: data.slug, title: data.title } };
	});
