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
