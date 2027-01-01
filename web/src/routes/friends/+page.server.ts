import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const { items } = await ok(api(event).GET('/v1/me/friends'));
	// shortcut: one question for each friend, of at most 200; ask for many at once if the page gets slow.
	const friends = await Promise.all(
		items.map(async (f) => {
			const { data } = await attempt(
				api(event).GET('/v1/users/{user}', { params: { path: { user: f.user_id } } })
			);
			// One who deleted their account keeps no name.
			return { ...f, name: data?.username ?? '', avatar: data?.avatar_url ?? '' };
		})
	);
	return { friends };
}

export const actions = {
	/** By user name, which is how people know each other. */
	add: async (event) => {
		const { csrf } = await signedIn(event);
		const { name } = read(await event.request.formData(), 'name');
		const found = await attempt(
			api(event).GET('/v1/users/{user}', { params: { path: { user: name.trim() } } })
		);
		if (found.problem) return fail(found.problem.status, { problem: found.problem, name });
		const { problem } = await attempt(
			api(event).PUT('/v1/me/friends/{id}', { params: { header: csrf, path: { id: found.data!.id } } })
		);
		if (problem) return fail(problem.status, { problem, name });
	},
	accept: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).PUT('/v1/me/friends/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	},
	/** Also declines a request and takes one back. */
	remove: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/me/friends/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
