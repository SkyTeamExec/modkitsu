import { error, fail, redirect } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { managed } from '#lib/server/projects.ts';

export async function load(event) {
	if (!atLeast((await event.parent()).role, 'maintainer')) error(404, 'Not found');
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
