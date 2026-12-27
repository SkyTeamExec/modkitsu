import { fail } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

const scopes = [
	'profile:read',
	'project:read',
	'project:write',
	'version:write',
	'skin:write',
	'player:write'
] as const;

export async function load(event) {
	await event.parent();
	const { items } = await ok(api(event).GET('/v1/me/tokens'));
	return { tokens: items };
}

export const actions = {
	create: async (event) => {
		const { csrf } = await signedIn(event);
		const form = await event.request.formData();
		const { name, days } = read(form, 'name', 'days');
		const values = { name, days, scopes: scopes.filter((scope) => form.getAll('scope').includes(scope)) };
		const { data, problem } = await attempt(
			api(event).POST('/v1/me/tokens', {
				params: { header: csrf },
				body: { name, scopes: values.scopes, expires_in_days: Number(days) }
			})
		);
		if (problem) return fail(problem.status, { problem, values });
		return { created: { name, token: data!.token } };
	},
	revoke: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/me/tokens/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
