import { error, fail } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { picture } from '#lib/server/images.ts';
import { managed } from '#lib/server/projects.ts';
import { complete } from '#lib/server/upload.ts';

export async function load(event) {
	const { project, role } = await event.parent();
	if (!atLeast(role, 'maintainer')) error(404, 'Not found');
	return { images: project.gallery.map((sha512) => ({ sha512, cover: picture(sha512, 'cover')! })) };
}

export const actions = {
	begin: async (event) => {
		const { csrf, project } = await managed(event);
		const { filename, size, purpose } = read(await event.request.formData(), 'filename', 'size', 'purpose');
		const { data, problem } = await attempt(
			api(event).POST('/v1/projects/{id}/uploads', {
				params: { header: csrf, path: { id: project.id } },
				body: { filename, size_bytes: Number(size), purpose: purpose === 'icon' ? 'icon' : 'gallery' }
			})
		);
		if (problem) return fail(problem.status, { problem });
		return { id: data!.id, url: data!.url };
	},
	complete,
	remove: async (event) => {
		const { csrf, project } = await managed(event);
		const { sha512 } = read(await event.request.formData(), 'sha512');
		const { problem } = await attempt(
			api(event).DELETE('/v1/projects/{id}/images/{sha512}', {
				params: { header: csrf, path: { id: project.id, sha512 } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
