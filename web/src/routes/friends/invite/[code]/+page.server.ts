import { error, fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const { code } = event.params;
	if (!/^[A-Z0-9]{1,64}$/.test(code)) error(404, 'Not found');
	const { user_id } = await ok(api(event).GET('/v1/friend-invites/{code}', { params: { path: { code } } }));
	const person = await ok(api(event).GET('/v1/users/{user}', { params: { path: { user: user_id } } }));
	return {
		name: person.display_name || person.username,
		username: person.username,
		avatar: person.avatar_url
	};
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const { problem } = await attempt(
			api(event).POST('/v1/friend-invites/{code}', {
				params: { header: csrf, path: { code: event.params.code } }
			})
		);
		if (problem) return fail(problem.status, { problem });
		redirect(303, '/friends');
	}
};
