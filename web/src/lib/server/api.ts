import { CATALOG_URL, IDENTITY_URL, SEARCH_URL } from '$app/env/private';
import { error, type Cookies, type RequestEvent } from '@sveltejs/kit';
import createClient from 'openapi-fetch';
import type { components, paths } from '#lib/api/schema.d.ts';

export type Project = components['schemas']['project'];
export type Version = components['schemas']['version'];
export type SearchItem = components['schemas']['searchResults']['items'][number];

export const SESSION_COOKIE = '__Host-session';

/** The service behind a path, as the gateway routes it (deploy/values, deploy/dev/envoy.yaml). */
export function upstream(path: string): string {
	if (path === '/v1/search' || /^\/v1\/projects\/[^/]+\/similar$/.test(path)) return SEARCH_URL;
	if (path !== '/v1/me/projects' && /^\/v1\/(auth|me|users)(\/|$)/.test(path)) return IDENTITY_URL;
	return CATALOG_URL;
}

/**
 * The API as the visitor who sent `event`. It calls the services directly, not
 * through the gateway, so that rate limits count the visitor's address.
 */
export function api(event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>) {
	return createClient<paths>({
		baseUrl: 'http://gateway',
		fetch: (request) => {
			const { pathname, search } = new URL(request.url);
			const headers = new Headers(request.headers);
			headers.set('x-forwarded-for', event.getClientAddress());
			const session = event.cookies.get(SESSION_COOKIE);
			if (session) headers.set('cookie', `${SESSION_COOKIE}=${session}`);
			return fetch(new Request(upstream(pathname) + pathname + search, request), {
				headers,
				redirect: 'manual',
				signal: AbortSignal.timeout(10_000)
			});
		}
	});
}

/** The body of a successful answer; anything else becomes the matching error page. */
export async function ok<T>(call: Promise<{ data?: T; response: Response }>): Promise<T> {
	const result = await call.catch((cause) => {
		console.error('api call failed', cause);
		return undefined;
	});
	if (result?.data !== undefined) return result.data;
	const status = result?.response.status;
	if (status === 404) error(404, 'Not found');
	if (status === 429) error(429, 'Too many requests');
	if (status && status < 500) error(400, 'Bad request');
	error(503, 'Service unavailable');
}

/** Hands the session cookie that identity set or cleared on to the browser. */
export function forwardSession(response: Response, cookies: Cookies) {
	for (const line of response.headers.getSetCookie()) {
		const [, name, value] = /^([^=]+)=([^;]*)/.exec(line) ?? [];
		if (name !== SESSION_COOKIE) continue;
		const maxAge = Number(/;\s*max-age=(-?\d+)/i.exec(line)?.[1] ?? 0);
		cookies.set(name, value, {
			path: '/',
			httpOnly: true,
			secure: true,
			sameSite: 'lax',
			maxAge: Math.max(maxAge, 0),
			encode: (v) => v
		});
	}
}
