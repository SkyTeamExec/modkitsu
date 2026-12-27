import { fail, redirect } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { managed } from '#lib/server/projects.ts';
import { answers, standing } from '#lib/server/standing.ts';

export async function load(event) {
	const { project, role } = await event.parent();
	// Who only uploads has nothing to change here.
	if (!atLeast(role, 'maintainer')) redirect(307, `/dashboard/${project.slug}/versions`);
	const { items } = await ok(
		api(event).GET('/v1/projects/{id}/versions', { params: { path: { id: project.id } } })
	);
	return standing(event, project, role, items);
}

async function change(
	event: Parameters<typeof managed>[0],
	body: Partial<Record<'title' | 'summary' | 'license' | 'body_md', string>> & {
		visibility?: 'draft' | 'unlisted' | 'public';
	}
) {
	const { csrf, project } = await managed(event);
	return attempt(
		api(event).PATCH('/v1/projects/{id}', { params: { header: csrf, path: { id: project.id } }, body })
	);
}

export const actions = {
	...answers,
	save: async (event) => {
		const names = ['title', 'summary', 'license', 'body_md'] as const;
		const values = read(await event.request.formData(), ...names);
		const { problem } = await change(event, values);
		if (problem) return fail(problem.status, { problem, values });
	},
	visibility: async (event) => {
		const { visibility } = read(await event.request.formData(), 'visibility');
		// Anything else is refused by catalog.
		const { problem } = await change(event, { visibility: visibility as 'draft' });
		if (problem) return fail(problem.status, { refused: problem });
	},
	remove: async (event) => {
		const { csrf, project } = await managed(event);
		const { slug } = read(await event.request.formData(), 'slug');
		if (slug !== project.slug)
			return fail(422, {
				removal: { code: 'unconfirmed', detail: `Write ${project.slug} to delete this project.` }
			});
		const { problem } = await attempt(
			api(event).DELETE('/v1/projects/{id}', { params: { header: csrf, path: { id: project.id } } })
		);
		if (problem) return fail(problem.status, { removal: problem });
		redirect(303, '/dashboard');
	}
};
