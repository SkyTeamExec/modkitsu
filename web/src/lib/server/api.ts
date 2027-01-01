import {
	ANALYTICS_URL,
	CATALOG_URL,
	COMMUNITY_URL,
	FILE_URL,
	FLEET_URL,
	IDENTITY_URL,
	MODERATION_URL,
	NOTIFICATION_URL,
	REVENUE_URL,
	SEARCH_URL
} from '$app/env/private';
import { error, type Cookies, type RequestEvent } from '@sveltejs/kit';
import createClient from 'openapi-fetch';
import type { components, paths } from '#lib/api/schema.d.ts';

export type Project = components['schemas']['project'];
export type Collection = components['schemas']['collection'];
export type Version = components['schemas']['version'];
export type ReviewItem = components['schemas']['reviewItem'];
export type Decision = components['schemas']['decision'];
export type Member = components['schemas']['member'];
export type SearchItem = components['schemas']['searchResults']['items'][number];

export const SESSION_COOKIE = '__Host-session';
const FLOW_COOKIE = '__Host-oauth';
/** Who a provider confirmed, while they choose between a new account and one they have. */
const PENDING_COOKIE = '__Host-pending';

/** Each part of the site, by what it does for people. */
export const PARTS: [string, string, string][] = [
	['Signing in and accounts', IDENTITY_URL, 'identity'],
	['Projects', CATALOG_URL, 'catalog'],
	['Search', SEARCH_URL, 'search'],
	['Uploads and downloads', FILE_URL, 'file'],
	['Moderation', MODERATION_URL, 'moderation'],
	['Community', COMMUNITY_URL, 'community'],
	['Notifications', NOTIFICATION_URL, 'notification'],
	['Statistics', ANALYTICS_URL, 'analytics'],
	['Rewards', REVENUE_URL, 'revenue'],
	['Hosting', FLEET_URL, 'fleet']
];

/** The service behind a path, as the gateway routes it (deploy/values, deploy/dev/envoy.yaml). */
export function upstream(path: string): string {
	if (/^\/v1\/projects\/[^/]+\/stats$/.test(path)) return ANALYTICS_URL;
	if (/^\/v1\/(me\/(revenue|payouts)|admin\/revenue)(\/|$)/.test(path)) return REVENUE_URL;
	if (
		path === '/v1/search' ||
		path.startsWith('/v1/content/') ||
		/^\/v1\/projects\/[^/]+\/similar$/.test(path)
	)
		return SEARCH_URL;
	if (/^\/v1\/(uploads\/|(versions|projects|organizations)\/[^/]+\/uploads$)/.test(path)) return FILE_URL;
	if (/^\/v1\/versions\/[^/]+\/test-download$/.test(path)) return FILE_URL;
	if (/^\/v1\/(moderation|reports)(\/|$)/.test(path)) return MODERATION_URL;
	if (/^\/v1\/(comments\/|me\/follows$|followers$|projects\/[^/]+\/(follow|comments)$)/.test(path))
		return COMMUNITY_URL;
	if (
		/^\/v1\/(collections|logs|me\/logs|shared-instances|me\/shared-instances|me\/friends|me\/presence|me\/blocks|me\/friend-settings|me\/friend-invite|friend-invites)(\/|$)/.test(
			path
		)
	)
		return COMMUNITY_URL;
	if (/^\/v1\/me\/notification(s|-preferences)(\/|$)/.test(path)) return NOTIFICATION_URL;
	if (
		/^\/v1\/(nodes|servers|play|worlds|listings|loaders|plans|billing|me\/(plan|webhook|subscription|invoices|server-invitations)|admin\/fleet|status)(\/|$)/.test(
			path
		)
	)
		return FLEET_URL;
	// Under /v1/me, but about projects.
	if (/^\/v1\/me\/(projects|modrinth\/.+|invitations|organizations)$/.test(path)) return CATALOG_URL;
	if (/^\/v1\/(auth|me|users)(\/|$)/.test(path)) return IDENTITY_URL;
	return CATALOG_URL;
}

/**
 * The API as the visitor who sent `event`. It calls the services directly, not
 * through the gateway, so that rate limits count the visitor's address.
 */
export function api(event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>) {
	return createClient<paths>({
		baseUrl: 'http://gateway',
		fetch: async (request) => {
			const { pathname, search } = new URL(request.url);
			const headers = new Headers(request.headers);
			headers.set('x-forwarded-for', event.getClientAddress());
			const session = event.cookies.get(SESSION_COOKIE);
			const pending = pathname.endsWith('/pending') && event.cookies.get(PENDING_COOKIE);
			const sends = [
				...(session ? [`${SESSION_COOKIE}=${session}`] : []),
				...(pending ? [`${PENDING_COOKIE}=${pending}`] : [])
			];
			if (sends.length) headers.set('cookie', sends.join('; '));
			const sent = new Request(upstream(pathname) + pathname + search, {
				method: request.method,
				headers,
				// Whole, as the launcher runs this too, and not every browser sends a stream.
				body: request.method === 'GET' ? undefined : await request.arrayBuffer()
			});
			return fetch(sent, {
				headers,
				redirect: 'manual',
				// Completing an upload hashes the whole file.
				signal: AbortSignal.timeout(pathname.endsWith('/complete') ? 300_000 : 10_000)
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

export type Problem = { status: number; code: string; detail: string };

// Where the API speaks in field names, or a person needs to know what to do.
const details: Record<string, string> = {
	forbidden: 'Your role does not allow this.',
	last_account: 'This is your only way to sign in. Link another account first.',
	invalid_version_number: 'Use up to 64 letters, digits and . _ + - and begin with a letter or digit.',
	invalid_body: 'The description is too long: at most 64 KiB.',
	invalid_changelog: 'The changelog is too long: at most 64 KiB.',
	invalid_shares: 'The shares must add up to 100%.',
	invalid_size: 'This file is empty or too large.',
	invalid_code: 'That code is wrong or was already used. Wait for the next one.',
	no_published_version: 'A project can be shown once one of its versions is published.',
	not_uploaded: 'The file did not arrive. Upload it again.',
	too_many_collections: 'You have 100 collections already. Delete one first.',
	collection_full: 'This collection holds 500 projects already.',
	account_taken: 'This belongs to another account of ModKitsu.',
	second_account: 'Your account is linked to another one of this site already. Unlink that one first.',
	own_role: 'You cannot change your own role.',
	username_taken: 'Somebody already has this user name.',
	slug_taken: 'This address is already in use.',
	slug_at_modrinth:
		'A project at Modrinth has this address. If it is yours, copy it; otherwise choose another.',
	modrinth_unavailable:
		'Modrinth does not answer, so we cannot check whether the address is free. Try again soon.',
	project_hidden: 'Moderators have blocked this project, so it cannot be deleted.',
	malicious_file: 'A file of this version is malicious, so it cannot be published.',
	not_scanned: 'A file has no scan result yet. Try again in a moment.',
	too_many_attempts: 'Too many attempts. Wait five minutes, then try again.'
};

/** The outcome of a change a person asked for: `problem` says what to show them if it failed. */
export async function attempt<T>(
	call: Promise<{ data?: T; error?: { code?: string; detail?: string }; response: Response }>
): Promise<{ data?: T; problem?: Problem }> {
	try {
		const { data, error, response } = await call;
		if (response.ok) return { data };
		const { status } = response;
		if (status < 500) {
			const code = error?.code ?? 'unknown';
			const said = error?.detail ?? 'this did not work';
			let detail = details[code] ?? `${said[0]?.toUpperCase()}${said.slice(1).replace(/\.$/, '')}.`;
			if (status === 429 && !details[code]) detail = 'Too many requests. Wait a minute, then try again.';
			if (status === 401) detail = 'Your session has ended. Sign in again.';
			return { problem: { status, code, detail } };
		}
	} catch (cause) {
		console.error('api call failed', cause);
	}
	return {
		problem: { status: 503, code: 'unavailable', detail: 'This is not working right now. Try again soon.' }
	};
}

/** Hands the cookies that identity set or cleared on to the browser: the session, and the one of a sign-in on its way. */
export function forwardSession(response: Response, cookies: Cookies) {
	for (const line of response.headers.getSetCookie()) {
		const [, name, value] = /^([^=]+)=([^;]*)/.exec(line) ?? [];
		if (!name || value === undefined || ![SESSION_COOKIE, FLOW_COOKIE, PENDING_COOKIE].includes(name))
			continue;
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
