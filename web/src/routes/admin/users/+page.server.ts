import { fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	const { username } = await admin(event);
	const q = event.url.searchParams.get('q')?.trim() ?? '';
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/users', { params: { query: { q: q || undefined, cursor } } })
	);
	return { q, me: username, people: items, next: next_cursor, asked: event.url.searchParams.get('role') };
}

type Role = 'user' | 'creator' | 'moderator' | 'admin';
export const actions = {
	role: async (event) => {
		const { csrf } = await admin(event);
		const { id, role, q } = read(await event.request.formData(), 'id', 'role', 'q');
		// The API checks the role.
		const { problem } = await attempt(
			api(event).PUT('/v1/users/{id}/role', {
				params: { header: csrf, path: { id } },
				body: { role: role as Role }
			})
		);
		if (problem) return fail(problem.status, { id, problem });
		redirect(303, q ? `?${new URLSearchParams({ q })}` : '/admin/users');
	}
};
