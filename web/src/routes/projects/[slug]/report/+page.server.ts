import { error, fail } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { allVersions, project } from '#lib/server/projects.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const { project: found } = await event.parent();
	if (found.visibility !== 'public' && found.visibility !== 'unlisted') error(404, 'Not found');
	const versions = await allVersions(event, found.id);
	return {
		versions: versions
			.filter((v) => v.status === 'published')
			.map(({ id, version_number }) => ({ id, version_number }))
	};
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = await project(event, event.params.slug);
		const values = read(await event.request.formData(), 'version', 'reason');
		const { problem } = await attempt(
			api(event).POST('/v1/reports', {
				params: { header: csrf },
				body: { project_id: id, reason: values.reason, ...(values.version && { version_id: values.version }) }
			})
		);
		if (problem) return fail(problem.status, { problem, values });
		return { sent: true };
	}
};
