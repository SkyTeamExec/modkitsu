import { fail, redirect } from '@sveltejs/kit';
import { api, attempt, forwardSession } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export const actions = {
	delete: async (event) => {
		const { username, csrf } = await signedIn(event);
		const { confirm } = read(await event.request.formData(), 'confirm');
		if (confirm !== username)
			return fail(422, {
				problem: { code: 'invalid_confirm', detail: `Write ${username} to delete this account.` }
			});
		const call = api(event).DELETE('/v1/me', { params: { header: csrf } });
		const { problem } = await attempt(call);
		if (problem) return fail(problem.status, { problem });
		forwardSession((await call).response, event.cookies);
		redirect(303, '/');
	}
};
