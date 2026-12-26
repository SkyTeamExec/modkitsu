import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { picture } from '#lib/server/images.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/me/projects', { params: { query: { cursor } } })
	);
	const invitations = await ok(api(event).GET('/v1/me/invitations'));
	return {
		invitations: invitations.items,
		projects: items.map(({ id, slug, title, type, visibility, icon, downloads, updated_at }) => ({
			...{ id, slug, title, type, visibility, downloads, updated_at },
			icon: picture(icon, 'icon')
		})),
		next: next_cursor
	};
}

export const actions = {
	accept: async (event) => {
		const { csrf } = await signedIn(event);
		const { project } = read(await event.request.formData(), 'project');
		const { problem } = await attempt(
			api(event).POST('/v1/projects/{id}/members/accept', { params: { header: csrf, path: { id: project } } })
		);
		if (problem) return fail(problem.status, { problem });
	},
	decline: async (event) => {
		const { csrf, id } = await signedIn(event);
		const { project } = read(await event.request.formData(), 'project');
		const { problem } = await attempt(
			api(event).DELETE('/v1/projects/{id}/members/{user_id}', {
				params: { header: csrf, path: { id: project, user_id: id! } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
