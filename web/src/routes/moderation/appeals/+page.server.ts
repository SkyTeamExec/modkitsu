import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { cards } from '#lib/server/queue.ts';
import { staff } from '#lib/server/session.ts';

export async function load(event) {
	await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/moderation/appeals', { params: { query: { cursor } } })
	);
	const rows = await cards(
		event,
		items.map((a) => ({ ...a, by: a.user_id }))
	);
	// Which version was rejected: its number says more than "a version".
	const versions = await Promise.all(
		rows.map((a) =>
			a.version_id
				? api(event).GET('/v1/projects/{id}/versions', {
						params: { path: { id: a.project_id }, query: { limit: 100 } }
					})
				: undefined
		)
	);
	return {
		appeals: rows.map((a, i) => ({
			...a,
			version: versions[i]?.data?.items.find((v) => v.id === a.version_id)?.version_number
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
