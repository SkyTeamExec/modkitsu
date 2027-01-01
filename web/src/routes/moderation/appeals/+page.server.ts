import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { named, people, projects } from '#lib/server/names.ts';
import { staff } from '#lib/server/session.ts';

export async function load(event) {
	await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/moderation/appeals', { params: { query: { cursor } } })
	);
	const [projectNames, names] = await Promise.all([
		projects(
			event,
			items.map((a) => a.project_id)
		),
		people(
			event,
			items.map((a) => a.user_id)
		)
	]);
	return {
		appeals: items.map((a) => ({
			...a,
			project: projectNames[a.project_id],
			title: named(projectNames, a.project_id, (p) => p.title, 'Deleted project'),
			by: named(names, a.user_id, (u) => u.username, 'Deleted account')
		})),
		next: next_cursor
	};
}

export const actions = {
	default: async (event) => {
		const { csrf } = await staff(event);
		const { id, decision, reason } = read(await event.request.formData(), 'id', 'decision', 'reason');
		const { problem } = await attempt(
			api(event).POST('/v1/moderation/appeals/{id}/decision', {
				params: { header: csrf, path: { id } },
				body: { decision: decision as 'accept', reason }
			})
		);
		if (problem) return fail(problem.status, { id, problem, reason, decision });
	}
};
