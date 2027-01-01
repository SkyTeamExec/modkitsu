import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { email } = await signedIn(event);
	const [{ items }, hook] = await Promise.all([
		ok(api(event).GET('/v1/me/notification-preferences')),
		// A site without hosting has no webhooks.
		api(event).GET('/v1/me/webhook')
	]);
	return { webhook: hook.data?.url, email, preferences: items.map((p) => ({ ...p, id: p.kind })) };
}

export const actions = {
	webhook: async (event) => {
		const { csrf } = await signedIn(event);
		const { url } = read(await event.request.formData(), 'url');
		const params = { header: csrf };
		const { problem } = await attempt(
			url
				? api(event).PUT('/v1/me/webhook', { params, body: { url } })
				: api(event).DELETE('/v1/me/webhook', { params })
		);
		if (problem) return fail(problem.status, { problem });
	},
	preferences: async (event) => {
		const { csrf } = await signedIn(event);
		const form = await event.request.formData();
		const { items: now } = await ok(api(event).GET('/v1/me/notification-preferences'));
		// A box that is not checked is not sent.
		const items = now.map(({ kind }) => ({
			kind,
			inbox: form.has(`inbox-${kind}`),
			email: form.has(`email-${kind}`)
		}));
		const { problem } = await attempt(
			api(event).PUT('/v1/me/notification-preferences', { params: { header: csrf }, body: { items } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
