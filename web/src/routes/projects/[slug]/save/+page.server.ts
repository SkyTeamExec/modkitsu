import { fail, redirect } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { createCollection } from '#lib/server/collections.ts';
import { read } from '#lib/server/form.ts';
import { project } from '#lib/server/projects.ts';
import { signedIn } from '#lib/server/session.ts';

// The layout of the project loads the collections, for its dialog.
export const load = async (event) => void (await signedIn(event));

export const actions = {
	toggle: async (event) => {
		const { csrf } = await signedIn(event);
		const { keep, drop } = read(await event.request.formData(), 'keep', 'drop');
		const { id: project_id } = await project(event, event.params.slug);
		const params = { header: csrf, path: { id: keep || drop, project_id } };
		const { problem } = await attempt(
			keep
				? api(event).PUT('/v1/collections/{id}/projects/{project_id}', { params })
				: api(event).DELETE('/v1/collections/{id}/projects/{project_id}', { params })
		);
		if (problem) return fail(problem.status, { problem });
		redirect(303, event.url.pathname);
	},
	create: async (event) => {
		const { csrf } = await signedIn(event);
		const { name } = read(await event.request.formData(), 'name');
		const { id: project_id } = await project(event, event.params.slug);
		const made = await createCollection(event, csrf, { name });
		if (!made.data) return fail(made.problem!.status, { problem: made.problem! });
		const { problem } = await attempt(
			api(event).PUT('/v1/collections/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: made.data.id, project_id } }
			})
		);
		if (problem) return fail(problem.status, { problem });
		redirect(303, event.url.pathname);
	}
};
