import { error, fail } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { appeal } from '#lib/server/appeal.ts';
import { read } from '#lib/server/form.ts';
import { outside } from '#lib/server/images.ts';
import { markdown } from '#lib/server/markdown.ts';
import { allVersions, managed } from '#lib/server/projects.ts';
import { complete } from '#lib/server/upload.ts';

export async function load(event) {
	const { project, role } = await event.parent();
	const { id } = event.params;
	const version = (await allVersions(event, project.id)).find((v) => v.id === id);
	if (!version) error(404, 'Not found');
	// Moderation tells uploaders and above.
	const decisions =
		version.status === 'draft' || !atLeast(role, 'uploader')
			? []
			: (
					await ok(
						api(event).GET('/v1/moderation/versions/{id}/decisions', {
							params: { path: { id }, query: { limit: 100 } }
						})
					)
				).items;
	return { version, decisions, changelog: markdown(version.changelog_md, outside) };
}

export const actions = {
	appeal,
	complete,
	begin: async (event) => {
		const { csrf } = await managed(event);
		const { filename, size, primary } = read(await event.request.formData(), 'filename', 'size', 'primary');
		const { data, problem } = await attempt(
			api(event).POST('/v1/versions/{id}/uploads', {
				params: { header: csrf, path: { id: event.params.id } },
				body: { filename, size_bytes: Number(size), primary: primary === 'true' }
			})
		);
		if (problem) return fail(problem.status, { problem });
		return { id: data!.id, url: data!.url };
	},
	submit: async (event) => {
		const { csrf } = await managed(event);
		const { problem } = await attempt(
			api(event).POST('/v1/versions/{id}/submit', {
				params: { header: csrf, path: { id: event.params.id } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
