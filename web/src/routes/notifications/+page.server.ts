import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor, unread } = await ok(
		api(event).GET('/v1/me/notifications', { params: { query: { cursor } } })
	);
	return { items, next: next_cursor, waiting: unread };
}

export const actions = {
	/** Marks one, or without an id all of them. */
	read: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).POST('/v1/me/notifications/read', {
				params: { header: csrf },
				body: id ? { ids: [id] } : {}
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
