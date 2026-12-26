import { fail, redirect } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { appeal } from '#lib/server/appeal.ts';
import { managed } from '#lib/server/projects.ts';

export async function load(event) {
	const { project, role } = await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const path = { id: project.id };
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/projects/{id}/versions', { params: { path, query: { cursor } } })
	);
	let decisions = undefined;
	if (project.visibility === 'hidden' && atLeast(role, 'maintainer')) {
		const all = await ok(
			api(event).GET('/v1/moderation/projects/{id}/decisions', { params: { path, query: { limit: 100 } } })
		);
		// The others are about single versions, which show them.
		decisions = all.items.filter(({ decision }) => decision === 'hidden' || decision === 'restored');
	}
	const ready =
		project.visibility === 'draft' &&
		atLeast(role, 'maintainer') &&
		items.some((v) => v.status === 'published');
	return { versions: items, next: next_cursor, decisions, ready };
}

export const actions = {
	appeal,
	leave: async (event) => {
		const { csrf, project, id } = await managed(event);
		const { problem } = await attempt(
			api(event).DELETE('/v1/projects/{id}/members/{user_id}', {
				params: { header: csrf, path: { id: project.id, user_id: id! } }
			})
		);
		if (problem?.status === 404 && project.organization)
			problem.detail = `You are here through ${project.organization.name}. Leave the organization instead.`;
		if (problem) return fail(problem.status, { leave: problem });
		redirect(303, '/dashboard');
	},
	publish: async (event) => {
		const { csrf, project } = await managed(event);
		const { problem } = await attempt(
			api(event).PATCH('/v1/projects/{id}', {
				params: { header: csrf, path: { id: project.id } },
				body: { visibility: 'public' }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
