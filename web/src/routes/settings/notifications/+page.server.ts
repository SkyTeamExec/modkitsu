import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { email } = await signedIn(event);
	const { items } = await ok(api(event).GET('/v1/me/notification-preferences'));
	return { email, preferences: items.map((p) => ({ ...p, id: p.kind })) };
}

export const actions = {
	default: async (event) => {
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
