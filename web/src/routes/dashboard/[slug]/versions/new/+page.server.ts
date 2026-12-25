import { error, fail, redirect } from '@sveltejs/kit';
import { atLeast, LOADERS } from '#lib/content.ts';
import { api, attempt, type Version } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { managed } from '#lib/server/projects.ts';

type Kind = Version['dependencies'][number]['kind'];

export async function load(event) {
	const { project, role } = await event.parent();
	if (!atLeast(role, 'uploader') || project.visibility === 'hidden') error(404, 'Not found');
}

function readVersion(form: FormData) {
	const all = (name: string) => form.getAll(name).map((value) => String(value).trim());
	const { other_versions, ...fields } = read(
		form,
		...(['version_number', 'channel', 'side', 'changelog_md', 'other_versions'] as const)
	);
	const depends = all('dependency_kind');
	return {
		...fields,
		loaders: all('loader').filter((loader) => LOADERS.includes(loader)),
		game_versions: all('game_version'),
		other_versions,
		dependencies: all('dependency').map((project, n) => ({ project, kind: depends[n] ?? 'required' }))
	};
}

export const actions = {
	/** One more row for a dependency; also works without JavaScript. */
	more: async (event) => {
		const values = readVersion(await event.request.formData());
		return {
			values: { ...values, dependencies: [...values.dependencies, { project: '', kind: 'required' }] }
		};
	},
	create: async (event) => {
		const { csrf, project } = await managed(event);
		const values = readVersion(await event.request.formData());
		const refuse = (code: string, detail: string) => fail(422, { problem: { code, detail }, values });

		const dependencies: { project_id: string; kind: Kind }[] = [];
		for (const { project: named, kind } of values.dependencies) {
			if (!named) continue;
			// People may paste the link of the page.
			const slug = named.replace(/[?#].*$/, '').match(/([a-z0-9-]{3,64})\/?$/)?.[1];
			const found = slug
				? await attempt(api(event).GET('/v1/projects/{slug}', { params: { path: { slug } } }))
				: undefined;
			if (found?.problem && found.problem.status !== 404)
				return fail(found.problem.status, { problem: found.problem, values });
			if (!found?.data) return refuse('invalid_dependency', `There is no project "${named}".`);
			dependencies.push({ project_id: found.data.id, kind: kind as Kind });
		}
		const { data, problem } = await attempt(
			api(event).POST('/v1/projects/{id}/versions', {
				params: { header: csrf, path: { id: project.id } },
				body: {
					version_number: values.version_number,
					channel: values.channel as 'release',
					side: values.side as 'both',
					changelog_md: values.changelog_md,
					loaders: values.loaders,
					game_versions: [...values.game_versions, ...values.other_versions.split(/[\s,]+/).filter(Boolean)],
					dependencies
				}
			})
		);
		if (problem) return fail(problem.status, { problem, values });
		redirect(303, `/dashboard/${project.slug}/versions/${data!.id}`);
	}
};
