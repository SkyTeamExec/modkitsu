import { error, redirect } from '@sveltejs/kit';
import { api, forwardSession, SESSION_COOKIE } from '#lib/server/api.ts';
import { localPath, me } from '#lib/server/session.ts';

export async function load(event) {
	const asked = localPath(event.url.searchParams.get('next'));
	// Identity names the second step when a sign-in failed; go where that one leads.
	const url = new URL(asked, event.url);
	const next = url.pathname === '/signin/2fa' ? localPath(url.searchParams.get('next')) : asked;
	const session = await me(event);
	if (session && !('mfa_required' in session)) redirect(303, next);
	// The second step sends people without two-factor straight on.
	const problem = event.url.searchParams.get('problem');
	return {
		problem,
		returnTo: encodeURIComponent(`/signin/2fa?next=${encodeURIComponent(next)}`)
	};
}

export const actions = {
	signout: async (event) => {
		if (event.cookies.get(SESSION_COOKIE)) {
			// The session lives on unless identity says otherwise; do not claim it ended.
			const failed = (cause: unknown) => {
				console.error('sign out failed', cause);
				error(503, 'Service unavailable');
			};
			const { data, response } = await api(event).GET('/v1/me').catch(failed);
			if (data?.csrf_token) {
				const { response: ended } = await api(event)
					.POST('/v1/auth/logout', { params: { header: { 'X-CSRF-Token': data.csrf_token } } })
					.catch(failed);
				if (!ended.ok && ended.status !== 401) failed(ended.status);
				forwardSession(ended, event.cookies);
			} else if (response.status !== 401) failed(response.status);
		}
		redirect(303, '/');
	}
};
