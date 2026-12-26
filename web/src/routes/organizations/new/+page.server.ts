import { fail, redirect } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const values = read(await event.request.formData(), 'slug', 'name', 'summary');
		const { data, problem } = await attempt(
			api(event).POST('/v1/organizations', { params: { header: csrf }, body: values })
		);
		if (problem) return fail(problem.status, { problem, values });
		redirect(303, `/organizations/${data!.slug}/settings`);
	}
};
