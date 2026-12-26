import { fail, redirect } from '@sveltejs/kit';
import { api, attempt, forwardSession } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { destination, localPath, signedIn } from '#lib/server/session.ts';

export const load = (event) => ({
	welcome: event.url.searchParams.has('welcome'),
	next: destination(event.url.searchParams.get('next'))
});

export const actions = {
	profile: async (event) => {
		const { csrf } = await signedIn(event);
		const { next, ...values } = read(
			await event.request.formData(),
			...(['next', 'username', 'display_name'] as const)
		);
		const { problem } = await attempt(api(event).PATCH('/v1/me', { params: { header: csrf }, body: values }));
		if (problem) return fail(problem.status, { values, problem });
		// Somebody new goes on to where they wanted to sign in for.
		if (next && next !== '/') redirect(303, localPath(next));
	},
	picture: async (event) => {
		const { csrf } = await signedIn(event);
		const picture = (await event.request.formData()).get('picture');
		if (!(picture instanceof File) || !picture.size)
			return fail(422, {
				picture: { status: 422, code: 'invalid_image', detail: 'Choose a picture first.' }
			});
		const { problem } = await attempt(
			api(event).PUT('/v1/me/avatar', {
				params: { header: csrf },
				body: picture as unknown as string,
				bodySerializer: (body) => body as unknown as string,
				headers: { 'content-type': picture.type || 'application/octet-stream' }
			})
		);
		if (problem) return fail(problem.status, { picture: problem });
	},
	unpicture: async (event) => {
		const { csrf } = await signedIn(event);
		const { problem } = await attempt(api(event).DELETE('/v1/me/avatar', { params: { header: csrf } }));
		if (problem) return fail(problem.status, { picture: problem });
	},
	delete: async (event) => {
		const { username, csrf } = await signedIn(event);
		const { confirm } = read(await event.request.formData(), 'confirm');
		if (confirm !== username)
			return fail(422, {
				confirm: { code: 'invalid_confirm', detail: `Write ${username} to delete this account.` }
			});
		const call = api(event).DELETE('/v1/me', { params: { header: csrf } });
		const { problem } = await attempt(call);
		if (problem) return fail(problem.status, { confirm: problem });
		forwardSession((await call).response, event.cookies);
		redirect(303, '/');
	}
};
