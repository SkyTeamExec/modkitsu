import { fail } from '@sveltejs/kit';
import { api, attempt, forwardSession, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

type Provider = Awaited<ReturnType<typeof load>>['linked'][number];

export async function load(event) {
	await signedIn(event);
	const [{ items: linked }, { items: offered }] = await Promise.all([
		ok(api(event).GET('/v1/me/accounts')),
		ok(api(event).GET('/v1/auth/providers'))
	]);
	const { searchParams } = event.url;
	return {
		linked,
		offered,
		// What the provider sent somebody back with.
		done: searchParams.get('linked'),
		problem: searchParams.get('problem'),
		about: searchParams.get('provider')
	};
}

export const actions = {
	link: async (event) => {
		const { csrf } = await signedIn(event);
		const { provider } = read(await event.request.formData(), 'provider');
		const call = api(event).POST('/v1/me/accounts/{provider}', {
			params: { header: csrf, path: { provider: provider as Provider } }
		});
		const { data, problem } = await attempt(call);
		if (problem) return fail(problem.status, { problem });
		forwardSession((await call).response, event.cookies);
		// Not a redirect: the security policy lets a form lead to this site only.
		return { go: data!.url, provider };
	},
	unlink: async (event) => {
		const { csrf } = await signedIn(event);
		const { provider } = read(await event.request.formData(), 'provider');
		const { problem } = await attempt(
			api(event).DELETE('/v1/me/accounts/{provider}', {
				params: { header: csrf, path: { provider: provider as Provider } }
			})
		);
		if (problem) return fail(problem.status, { problem });
	}
};
