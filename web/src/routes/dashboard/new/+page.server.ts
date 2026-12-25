import { fail, redirect } from '@sveltejs/kit';
import { TYPES, type ProjectType } from '#lib/content.ts';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const values = read(
			await event.request.formData(),
			...(['type', 'slug', 'title', 'summary', 'license', 'body_md'] as const)
		);
		const type = values.type as ProjectType;
		if (!(type in TYPES))
			return fail(422, { problem: { code: 'invalid_type', detail: 'Choose a type.' }, values });
		const { data, problem } = await attempt(
			api(event).POST('/v1/projects', { params: { header: csrf }, body: { ...values, type } })
		);
		if (problem) return fail(problem.status, { problem, values });
		redirect(303, `/dashboard/${data!.slug}`);
	}
};
