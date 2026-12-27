import { fail, redirect } from '@sveltejs/kit';
import { collectionForm, collections, createCollection } from '#lib/server/collections.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { id } = await signedIn(event);
	return {
		collections: await collections(event, id),
		asked: event.url.searchParams.has('new')
	};
}

export const actions = {
	default: async (event) => {
		const { csrf } = await signedIn(event);
		const values = collectionForm(await event.request.formData());
		const { data, problem } = await createCollection(event, csrf, values);
		if (!data) return fail(problem!.status, { problem: problem!, values });
		redirect(303, `/collections/${data.id}`);
	}
};
