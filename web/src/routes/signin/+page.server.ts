import { redirect } from '@sveltejs/kit';
import { api, forwardSession } from '#lib/server/api.ts';
import { localPath, me } from '#lib/server/session.ts';

export async function load(event) {
	const next = localPath(event.url.searchParams.get('next'));
	const session = await me(event);
	if (session && !('mfa_required' in session)) redirect(303, next);
	// The second step sends people without two-factor straight on.
	return { returnTo: encodeURIComponent(`/signin/2fa?next=${encodeURIComponent(next)}`) };
}

export const actions = {
	signout: async (event) => {
		const session = await me(event);
		if (session?.csrf_token) {
			const { response } = await api(event).POST('/v1/auth/logout', {
				params: { header: { 'X-CSRF-Token': session.csrf_token } }
			});
			forwardSession(response, event.cookies);
		}
		redirect(303, '/');
	}
};
