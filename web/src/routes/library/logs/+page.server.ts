import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const { items } = await ok(api(event).GET('/v1/me/logs'));
	return { logs: items };
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/logs/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
