import { error, fail } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, attempt, type Project } from '#lib/server/api.ts';
import { managed } from '#lib/server/projects.ts';
import { tags } from '#lib/server/tags.ts';

export async function load(event) {
	if (!atLeast((await event.parent()).role, 'maintainer')) error(404, 'Not found');
	return { listed: await tags(event, 'disclosure') };
}

async function change(
	event: Parameters<typeof managed>[0],
	body: Partial<Pick<Project, 'categories' | 'featured_categories' | 'disclosures'>>
) {
	const { csrf, project } = await managed(event);
	return attempt(
		api(event).PATCH('/v1/projects/{id}', { params: { header: csrf, path: { id: project.id } }, body })
	);
}

export const actions = {
	categories: async (event) => {
		const form = await event.request.formData();
		const categories = form.getAll('category').map(String);
		// Without JavaScript a category can be turned off and still be marked as featured.
		const featured = form.getAll('featured').map(String);
		const { problem } = await change(event, {
			categories,
			featured_categories: featured.filter((id) => categories.includes(id))
		});
		if (problem) return fail(problem.status, { categories: problem });
	},
	disclosures: async (event) => {
		const form = await event.request.formData();
		const disclosures = form.getAll('disclosure').map((id) => ({
			id: String(id),
			note: String(form.get(`note-${id}`) ?? '')
				.replaceAll('\r\n', '\n')
				.trim()
		}));
		const { problem } = await change(event, { disclosures });
		if (problem) return fail(problem.status, { disclosures: problem });
	}
};
