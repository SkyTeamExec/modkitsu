import { error, fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { cards } from '#lib/server/cards.ts';
import { read } from '#lib/server/form.ts';
import { managedOrganization } from '#lib/server/organizations.ts';

export async function load(event) {
	const { organization: found, role } = await event.parent();
	if (!role) error(404, 'Not found');
	const [inside, mine] = await Promise.all([
		// shortcut: the newest 100 public projects, add pages when an organization has more.
		ok(api(event).GET('/v1/projects', { params: { query: { organization: found.id, limit: 100 } } })),
		// Also drafts, which the public list leaves out.
		ok(api(event).GET('/v1/me/projects', { params: { query: { limit: 100 } } }))
	]);
	const own = mine.items.filter((p) => p.organization?.id === found.id);
	return {
		projects: await cards(event, [...own, ...inside.items.filter((p) => !own.some((o) => o.id === p.id))]),
		/** Those that could come in. Whether this person owns them, catalog checks. */
		free: mine.items.filter((p) => !p.organization).map(({ id, title }) => ({ value: id, label: title })),
		bringing: event.url.searchParams.get('do') === 'bring'
	};
}

export const actions = {
	bring: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { project } = read(await event.request.formData(), 'project');
		const { problem } = await attempt(
			api(event).PUT('/v1/organizations/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: organization.id, project_id: project } }
			})
		);
		if (problem) return fail(problem.status, { bring: problem });
	},
	take: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { project } = read(await event.request.formData(), 'project');
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: organization.id, project_id: project } }
			})
		);
		if (problem) return fail(problem.status, { take: problem });
	}
};
