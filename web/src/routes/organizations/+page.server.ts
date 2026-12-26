import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { picture } from '#lib/server/images.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const { items } = await ok(api(event).GET('/v1/me/organizations'));
	const mine = items.map((o) => ({ ...o, icon: picture(o.icon, 'icon') }));
	return { organizations: mine.filter((o) => o.accepted), invitations: mine.filter((o) => !o.accepted) };
}

export const actions = {
	accept: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).POST('/v1/organizations/{id}/members/accept', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	},
	/** Declines an invitation, or leaves. */
	leave: async (event) => {
		const { csrf, id: user_id } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}/members/{user_id}', {
				params: { header: csrf, path: { id, user_id: user_id! } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
