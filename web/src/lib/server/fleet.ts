import { error } from '@sveltejs/kit';
import type { RequestEvent } from '@sveltejs/kit';
import { api, ok } from '#lib/server/api.ts';
import { signedIn } from '#lib/server/session.ts';

/** The session of a page of the server platform, with what its buttons need. */
export async function member(event: Parameters<typeof signedIn>[0]) {
	const session = await signedIn(event);
	return { session, csrf: session.csrf_token ?? '', twoFactor: session.mfa_passed === true };
}

/** A node, for whoever may see it: a server is also shown to people who have no access to its node. */
export async function nodeOf(event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>, id: string) {
	return (await api(event).GET('/v1/nodes/{id}', { params: { path: { id } } })).data;
}

/** False while the platform is not switched on: the service then says nothing is there. */
export async function platformOpen(event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>) {
	const { response } = await api(event).GET('/v1/me/plan');
	if (response.status === 404) return false;
	if (!response.ok) error(503, 'Service unavailable');
	return true;
}

/** What a list is narrowed by, as its address has it. */
export function narrowed(url: URL) {
	const get = (key: string) => url.searchParams.get(key) || undefined;
	const online = get('online');
	return {
		...{ q: get('q'), status: get('status'), node_id: get('node_id'), cursor: get('cursor') },
		online: online === undefined ? undefined : online === 'true'
	};
}

/** The filters of an administrator, with the id of the owner they name; null if there is nobody like that. */
export async function byOwner(event: Pick<RequestEvent, 'cookies' | 'getClientAddress' | 'url'>) {
	const owner = event.url.searchParams.get('owner');
	if (!owner) return narrowed(event.url);
	const { data } = await api(event).GET('/v1/users/{user}', { params: { path: { user: owner } } });
	return data ? { ...narrowed(event.url), owner_id: data.id } : null;
}

/** Who the ids are, for lists of people. One that is gone keeps its id. */
export async function names(event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>, ids: string[]) {
	const found = await Promise.all(
		[...new Set(ids)].map(async (user) => {
			const { data } = await api(event).GET('/v1/users/{user}', { params: { path: { user } } });
			return [user, data?.username ?? user] as const;
		})
	);
	return Object.fromEntries(found);
}

export { ok };
