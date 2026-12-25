import { api, SESSION_COOKIE } from '#lib/server/api.ts';

/** GET /v1/me, or null for a visitor who is not signed in. */
export async function me(event: Parameters<typeof api>[0]) {
	if (!event.cookies.get(SESSION_COOKIE)) return null;
	try {
		return (await api(event).GET('/v1/me')).data ?? null;
	} catch (cause) {
		// Public pages keep working while identity is down.
		console.error('identity unavailable', cause);
		return null;
	}
}

/** Only a path on this site, so that signing in cannot lead elsewhere. */
export function localPath(path: string | null): string {
	return path && /^\/(?![/\\])[^\\\p{Cc}]*$/u.test(path) ? path : '/';
}
