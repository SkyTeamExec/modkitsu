import { fail, redirect } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { appeal } from '#lib/server/appeal.ts';
import { allVersions, managed } from '#lib/server/projects.ts';

export async function load(event) {
	const { project, role } = await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const path = { id: project.id };
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/projects/{id}/versions', { params: { path, query: { cursor } } })
	);
	const hidden = project.visibility === 'hidden';
	const reviewing = !project.approved && items.some((v) => v.status === 'in_review');
	let decisions = undefined;
	let changes = undefined;
	if ((hidden || (!project.approved && !reviewing)) && atLeast(role, 'maintainer')) {
		const all = await ok(
			api(event).GET('/v1/moderation/projects/{id}/decisions', { params: { path, query: { limit: 100 } } })
		);
		// The others are about single versions, which show them.
		if (hidden)
			decisions = all.items.filter(({ decision }) => decision === 'hidden' || decision === 'restored');
		else if (all.items[0]?.decision === 'returned') changes = all.items[0].reason;
	}
	const ready =
		project.visibility === 'draft' &&
		atLeast(role, 'maintainer') &&
		items.some((v) => v.status === 'published');
	// Without a file a version cannot be submitted.
	const drafts =
		project.visibility !== 'hidden' && atLeast(role, 'uploader')
			? items.filter((v) => v.status === 'draft' && v.files.length).length
			: 0;
	return { versions: items, next: next_cursor, decisions, changes, reviewing, ready, drafts };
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
	submit: async (event) => {
		const { csrf, project } = await managed(event);
		// Oldest first, so that they are published in order.
		for (const { id, status, files } of (await allVersions(event, project.id)).reverse()) {
			if (status !== 'draft' || !files.length) continue;
			const { problem } = await attempt(
				api(event).POST('/v1/versions/{id}/submit', { params: { header: csrf, path: { id } } })
			);
			if (problem) return fail(problem.status, { problem });
		}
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
