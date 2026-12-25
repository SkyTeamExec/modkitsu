import { fail } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

/** The form action behind Decisions.svelte. Moderation checks that the decision is the team's. */
export async function appeal(event: Parameters<typeof signedIn>[0]) {
	const { csrf } = await signedIn(event);
	const { decision, reason } = read(await event.request.formData(), 'decision', 'reason');
	const { problem } = await attempt(
		api(event).POST('/v1/moderation/decisions/{id}/appeal', {
			params: { header: csrf, path: { id: decision } },
			body: { reason }
		})
	);
	if (problem) return fail(problem.status, { appeal: { problem, reason } });
}
