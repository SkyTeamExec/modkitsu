import { fail, redirect } from '@sveltejs/kit';
import { api, attempt, forwardSession, ok } from '#lib/server/api.ts';
import { localPath, me } from '#lib/server/session.ts';

// Identity sends people here who signed in with a provider for the first time, and whose confirmed address
// an account has already.
export async function load(event) {
	const [session, { data, response }] = await Promise.all([me(event), api(event).GET('/v1/auth/pending')]);
	if (!data) {
		if (response.status !== 404) await ok(Promise.resolve({ response }));
		redirect(303, session ? '/' : '/signin?problem=expired');
	}
	if (session && 'mfa_required' in session) redirect(303, '/signin/2fa?next=%2Fsignin%2Flink');
	return { ...data, username: session?.username ?? null };
}

export const actions = {
	default: async (event) => {
		const session = await me(event);
		if (!session?.csrf_token) redirect(303, '/signin?problem=expired');
		const call = api(event).POST('/v1/me/accounts/pending', {
			params: { header: { 'X-CSRF-Token': session.csrf_token } }
		});
		const { data, problem } = await attempt(call);
		if (!data) {
			if (problem?.status === 404) redirect(303, '/signin?problem=expired');
			return fail(problem?.status ?? 503, { error: problem?.detail });
		}
		forwardSession((await call).response, event.cookies);
		redirect(303, localPath(data.redirect));
	}
};
