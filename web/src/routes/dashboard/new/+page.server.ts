import { fail, redirect } from '@sveltejs/kit';
import { atLeast, TYPES, type ProjectType } from '#lib/content.ts';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const { items } = await ok(api(event).GET('/v1/me/organizations'));
	const homes = items.filter((o) => o.accepted && atLeast(o.role, 'maintainer'));
	const wanted = event.url.searchParams.get('organization');
	return {
		/** Those this person may make a project in. */
		organizations: homes.map(({ id, name }) => ({ value: id, label: name })),
		organization: homes.find((o) => o.slug === wanted)?.id ?? ''
	};
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const values = read(
			await event.request.formData(),
			...(['type', 'slug', 'title', 'summary', 'license', 'body_md', 'organization'] as const)
		);
		const type = values.type as ProjectType;
		if (!(type in TYPES))
			return fail(422, { problem: { code: 'invalid_type', detail: 'Choose a type.' }, values });
		const { organization, ...fields } = values;
		const { data, problem } = await attempt(
			api(event).POST('/v1/projects', {
				params: { header: csrf },
				body: { ...fields, type, organization_id: organization || undefined }
			})
		);
		if (problem) return fail(problem.status, { problem, values });
		redirect(303, `/dashboard/${data!.slug}`);
	}
};
