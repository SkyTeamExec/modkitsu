import { fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { markdown } from '#lib/server/markdown.ts';
import { people } from '#lib/server/names.ts';
import { allVersions } from '#lib/server/projects.ts';
import { staff } from '#lib/server/session.ts';

export async function load(event) {
	const { id: me } = await staff(event);
	const { id } = event.params;
	const item = await ok(api(event).GET('/v1/moderation/items/{id}', { params: { path: { id } } }));
	// A deleted or unreachable project must not keep the item from being decided.
	const { data: project } = await attempt(
		api(event).GET('/v1/projects/{slug}', { params: { path: { slug: item.project_id } } })
	);
	const versions = item.version_id && project ? await allVersions(event, project.id) : [];
	const version = versions.find((v) => v.id === item.version_id);
	const by = (await people(event, [item.submitted_by]))[item.submitted_by ?? '']?.username;
	return {
		item,
		project: project && { slug: project.slug, title: project.title, summary: project.summary },
		body: markdown(project?.body_md ?? ''),
		version,
		changelog: markdown(version?.changelog_md ?? ''),
		by: by ?? 'Deleted account',
		own: item.submitted_by === me
	};
}

export const actions = {
	decide: async (event) => {
		const { csrf } = await staff(event);
		const { decision, reason } = read(await event.request.formData(), 'decision', 'reason');
		const { problem } = await attempt(
			api(event).POST('/v1/moderation/items/{id}/decision', {
				params: { header: csrf, path: { id: event.params.id } },
				body: { decision: decision as 'approve', reason }
			})
		);
		if (problem) return fail(problem.status, { problem, reason });
		redirect(303, '/moderation');
	}
};
