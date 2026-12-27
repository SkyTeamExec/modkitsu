import { fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { outside, picture } from '#lib/server/images.ts';
import { markdown } from '#lib/server/markdown.ts';
import { named, people } from '#lib/server/names.ts';
import { allVersions } from '#lib/server/projects.ts';
import { staff } from '#lib/server/session.ts';
import { tags } from '#lib/server/tags.ts';

// The list an item comes from.
const lists = { project: '/moderation', version: '/moderation/updates', report: '/moderation/reports' };

export async function load(event) {
	const { id: me } = await staff(event);
	const { id } = event.params;
	const item = await ok(api(event).GET('/v1/moderation/items/{id}', { params: { path: { id } } }));
	// A deleted or unreachable project must not keep the item from being decided.
	const { data: project, problem } = await attempt(
		api(event).GET('/v1/projects/{slug}', { params: { path: { slug: item.project_id } } })
	);
	const versions = item.version_id && project ? await allVersions(event, project.id).catch(() => []) : [];
	const find = (version: string | null) => versions.find((v) => v.id === version);
	const version = find(item.version_id);
	const names = await people(event, [item.submitted_by]);
	const known = project?.disclosures.length ? await tags(event, 'disclosure') : [];
	return {
		item,
		project: project ?? null,
		icon: picture(project?.icon ?? '', 'icon'),
		gallery: (project?.gallery ?? []).flatMap((sha512) => picture(sha512, 'cover') ?? []),
		disclosures: (project?.disclosures ?? []).map(({ id, note }) => ({
			...{ id, note },
			name: known.find((t) => t.id === id)?.name ?? id
		})),
		body: markdown(project?.body_md ?? '', outside),
		version,
		others: item.others.map((o) => ({ ...o, number: find(o.version_id)?.version_number ?? 'Unknown' })),
		changelog: markdown(version?.changelog_md ?? '', outside),
		title: project?.title ?? (problem?.status === 404 ? 'Deleted project' : 'Could not load'),
		// Nobody publishes what they could not read.
		approvable: !!project && (!item.version_id || !!version),
		by: named(names, item.submitted_by, (u) => u.username, 'Deleted account'),
		own: item.submitted_by === me,
		back: lists[item.kind]
	};
}

export const actions = {
	decide: async (event) => {
		const { csrf } = await staff(event);
		const { decision, reason, kind } = read(
			await event.request.formData(),
			...(['decision', 'reason', 'kind'] as const)
		);
		if (!decision)
			return fail(422, { problem: { code: 'no_decision', detail: 'Choose what to do.' }, reason, decision });
		const { problem } = await attempt(
			api(event).POST('/v1/moderation/items/{id}/decision', {
				params: { header: csrf, path: { id: event.params.id } },
				// Nobody has to explain why everything is fine.
				body: {
					decision: decision as 'approve',
					reason: reason || (decision === 'approve' ? 'All fine.' : '')
				}
			})
		);
		if (problem) return fail(problem.status, { problem, reason, decision });
		redirect(303, kind in lists ? lists[kind as keyof typeof lists] : '/moderation');
	}
};
