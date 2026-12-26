import { fail, type RequestEvent } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

/** Takes a withdrawal back that was not sent yet. */
export async function cancel(event: RequestEvent) {
	const { csrf } = await signedIn(event);
	const { id } = read(await event.request.formData(), 'id');
	const { problem } = await attempt(
		api(event).DELETE('/v1/me/payouts/{id}', { params: { header: csrf, path: { id } } })
	);
	if (problem) return fail(problem.status, { problem });
}
