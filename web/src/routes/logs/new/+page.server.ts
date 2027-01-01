import { fail, redirect } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
}

export const actions = {
	// What another page hands over, such as the console of a server: shown, not yet shared.
	draft: async (event) => {
		await signedIn(event);
		return read(await event.request.formData(), 'title', 'text');
	},
	share: async (event) => {
		const { csrf } = await signedIn(event);
		const { title, text } = read(await event.request.formData(), 'title', 'text');
		const { data, problem } = await attempt(
			api(event).POST('/v1/logs', { params: { header: csrf }, body: { title, text } })
		);
		if (problem) return fail(problem.status, { problem, title, text });
		redirect(303, `/logs/${data!.id}`);
	}
};
