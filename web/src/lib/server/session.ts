import { error, redirect, type RequestEvent } from '@sveltejs/kit';
import { api, ok, SESSION_COOKIE } from '#lib/server/api.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress' | 'locals' | 'request'>;

/** One question per page, though the layout, the section and the page all ask it. */
function whoami(event: Event) {
	const ask = () => api(event).GET('/v1/me');
	// A form can change the answer before its page is made.
	return event.request.method === 'GET' ? (event.locals.me ??= ask()) : ask();
}

/** GET /v1/me, or null for a visitor who is not signed in. */
export async function me(event: Event) {
	if (!event.cookies.get(SESSION_COOKIE)) return null;
	try {
		return (await whoami(event)).data ?? null;
	} catch (cause) {
		// Public pages keep working while identity is down.
		console.error('identity unavailable', cause);
		return null;
	}
}

/** The person behind a page or form that needs one; everybody else goes to sign in first. */
export async function signedIn(event: Event & Pick<RequestEvent, 'url'>) {
	const { pathname, search } = event.url;
	const next = encodeURIComponent(event.request.method === 'GET' ? pathname + search : pathname);
	if (!event.cookies.get(SESSION_COOKIE)) redirect(303, `/signin?next=${next}`);
	const asked = whoami(event);
	if ((await asked.catch(() => null))?.response.status === 401) redirect(303, `/signin?next=${next}`);
	const session = await ok(asked);
	if ('mfa_required' in session) redirect(303, `/signin/2fa?next=${next}`);
	return { ...session, csrf: { 'X-CSRF-Token': session.csrf_token ?? '' } };
}

export const isStaff = (role: string) => role === 'moderator' || role === 'admin';

/** A moderator or administrator. The services check this again on every call. */
export async function staff(event: Parameters<typeof signedIn>[0]) {
	const session = await signedIn(event);
	if (!isStaff(session.role)) error(404, 'Not found');
	// That page says why it is needed.
	if (!session.mfa_passed) redirect(303, '/settings/security');
	return session;
}

/** An administrator with two-factor. The services check this again on every call. */
export async function admin(event: Parameters<typeof signedIn>[0]) {
	const session = await staff(event);
	if (session.role !== 'admin') error(404, 'Not found');
	return session;
}

/** Only a path on this site, so that signing in cannot lead elsewhere. */
export function localPath(path: string | null): string {
	return path && /^\/(?![/\\])[^\\\p{Cc}]*$/u.test(path) ? path : '/';
}

/** Where somebody wants to go after signing in; identity names the second step on the way there. */
export function destination(path: string | null): string {
	const url = new URL(localPath(path), 'http://localhost');
	return url.pathname === '/signin/2fa' ? localPath(url.searchParams.get('next')) : localPath(path);
}
