import { fail, redirect } from '@sveltejs/kit';
import { api, forwardSession } from '#lib/server/api.ts';
import { localPath, me } from '#lib/server/session.ts';

export async function load(event) {
	const next = localPath(event.url.searchParams.get('next'));
	const session = await me(event);
	if (!session) redirect(303, `/signin?next=${encodeURIComponent(next)}`);
	if (!('mfa_required' in session)) redirect(303, next);
}

export const actions = {
	default: async (event) => {
		const next = localPath(event.url.searchParams.get('next'));
		const code = String((await event.request.formData()).get('code') ?? '').replace(/\s/g, '');
		if (!/^\d{6}$/.test(code)) return fail(422, { error: 'The code has six digits.' });
		const session = await me(event);
		if (!session?.csrf_token) redirect(303, `/signin?next=${encodeURIComponent(next)}`);
		const { response } = await api(event).POST('/v1/auth/mfa', {
			params: { header: { 'X-CSRF-Token': session.csrf_token } },
			body: { code }
		});
		if (response.ok) {
			forwardSession(response, event.cookies);
			redirect(303, next);
		}
		if (response.status === 422)
			return fail(422, { error: 'That code is wrong or was already used. Wait for the next one.' });
		if (response.status === 429)
			return fail(429, { error: 'Too many attempts. Wait five minutes, then try again.' });
		if (response.status === 409) redirect(303, next); // two-factor was turned off meanwhile
		return fail(503, { error: 'The code could not be checked right now. Try again in a few minutes.' });
	}
};
