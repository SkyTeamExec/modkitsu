import { fail } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { markdown } from '#lib/server/markdown.ts';
import { people } from '#lib/server/names.ts';
import { project } from '#lib/server/projects.ts';
import { isStaff, me, signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { project: found } = await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/projects/{id}/comments', { params: { path: { id: found.id }, query: { cursor } } })
	);
	const session = await me(event);
	const viewer = session && !('mfa_required' in session) ? session : null;
	// Only decides which buttons show; community checks again.
	const moderates = !!viewer && (isStaff(viewer.role) || atLeast(found.member_role, 'maintainer'));
	const authors = await people(
		event,
		items.map((c) => c.author_id)
	);
	const by = (id: string | null) => (id ? authors[id] : null);
	return {
		comments: items.map((c) => ({
			id: c.id,
			author: c.author_name,
			username: by(c.author_id)?.username,
			picture: by(c.author_id)?.avatar_url,
			created_at: c.created_at,
			body: markdown(c.body_md),
			mayRemove: moderates || c.author_id === viewer?.id
		})),
		next: next_cursor,
		// Sent with the form, so that sending it twice writes one comment.
		key: crypto.randomUUID()
	};
}

export const actions = {
	post: async (event) => {
		const { csrf } = await signedIn(event);
		const { body_md, key } = read(await event.request.formData(), 'body_md', 'key');
		const { id } = await project(event, event.params.slug);
		const { problem } = await attempt(
			api(event).POST('/v1/projects/{id}/comments', {
				params: { header: { ...csrf, 'Idempotency-Key': key }, path: { id } },
				body: { body_md }
			})
		);
		if (problem) return fail(problem.status, { problem, body_md });
	},
	remove: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/comments/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
