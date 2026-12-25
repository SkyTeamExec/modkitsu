import { error, redirect } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { project } from '#lib/server/projects.ts';
import { localPath, signedIn } from '#lib/server/session.ts';

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const { follow, back } = read(await event.request.formData(), 'follow', 'back');
		const { id, slug } = await project(event, event.params.slug);
		const params = { header: csrf, path: { id } };
		const { problem } = await attempt(
			follow
				? api(event).PUT('/v1/projects/{id}/follow', { params })
				: api(event).DELETE('/v1/projects/{id}/follow', { params })
		);
		// The button is on every tab of the project, which has no place to say more.
		if (problem) error(problem.status, problem.detail);
		redirect(303, back ? localPath(back) : `/projects/${slug}`);
	}
};
