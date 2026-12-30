import { fail } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

export const actions = {
	add: async (event) => {
		const { csrf } = await signedIn(event);
		const form = await event.request.formData();
		const { name, slim, edition } = read(form, 'name', 'slim', 'edition');
		const png = form.get('png');
		if (!(png instanceof File))
			return fail(422, { problem: { status: 422, code: 'invalid_skin', detail: 'Choose a picture first.' } });
		const { problem } = await attempt(
			api(event).POST('/v1/me/skins', {
				params: {
					header: csrf,
					query: { name, slim: slim === 'true', edition: edition === 'bedrock' ? 'bedrock' : 'java' }
				},
				body: png as unknown as string,
				bodySerializer: (body) => body as unknown as string,
				headers: { 'content-type': 'image/png' }
			})
		);
		if (problem) return fail(problem.status, { problem });
	},
	wear: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).PUT('/v1/me/skins/active', { params: { header: csrf }, body: { id } })
		);
		if (problem) return fail(problem.status, { problem });
	},
	remove: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/me/skins/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	},
	addCape: async (event) => {
		const { csrf } = await signedIn(event);
		const form = await event.request.formData();
		const { name } = read(form, 'name');
		const png = form.get('png');
		if (!(png instanceof File))
			return fail(422, { problem: { status: 422, code: 'invalid_cape', detail: 'Choose a picture first.' } });
		const { problem } = await attempt(
			api(event).POST('/v1/me/capes', {
				params: { header: csrf, query: { name } },
				body: png as unknown as string,
				bodySerializer: (body) => body as unknown as string,
				headers: { 'content-type': 'image/png' }
			})
		);
		if (problem) return fail(problem.status, { problem });
	},
	wearCape: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const params = { header: csrf };
		const { problem } = await attempt(
			id
				? api(event).PUT('/v1/me/capes/active', { params, body: { id } })
				: api(event).DELETE('/v1/me/capes/active', { params })
		);
		if (problem) return fail(problem.status, { problem });
	},
	removeCape: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/me/capes/{id}', { params: { header: csrf, path: { id } } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
