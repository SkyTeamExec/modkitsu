import { error, fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { byIds, cards } from '#lib/server/cards.ts';
import { collectionForm } from '#lib/server/collections.ts';
import { read } from '#lib/server/form.ts';
import { people } from '#lib/server/names.ts';
import { isStaff, me, signedIn } from '#lib/server/session.ts';

const size = 20;

export async function load(event) {
	const { id } = event.params;
	if (!/^[0-9a-f-]{36}$/i.test(id)) error(404, 'Not found');
	const { project_ids, ...collection } = await ok(
		api(event).GET('/v1/collections/{id}', { params: { path: { id } } })
	);
	const query = event.url.searchParams;
	const from = Math.max(0, Math.trunc(Number(query.get('cursor'))) || 0);
	const shown = project_ids.slice(from, from + size);
	const [found, names, viewer] = await Promise.all([
		byIds(event, shown),
		people(event, [collection.owner_id]),
		me(event)
	]);
	const owner = names[collection.owner_id];
	const known = viewer && 'id' in viewer ? viewer : null;
	const own = known?.id === collection.owner_id;
	return {
		collection,
		owner: owner && { ...owner, name: owner.display_name || owner.username },
		own,
		removes: own || (!!known && isStaff(known.role)),
		editing: own && query.has('edit'),
		projects: await cards(event, found),
		// Hidden or deleted since, or catalog did not answer.
		missing: shown.length - found.length,
		next: from + size < project_ids.length ? String(from + size) : null
	};
}

export const actions = {
	save: async (event) => {
		const { csrf } = await signedIn(event);
		const values = collectionForm(await event.request.formData());
		const { problem } = await attempt(
			api(event).PATCH('/v1/collections/{id}', {
				params: { header: csrf, path: { id: event.params.id } },
				body: values
			})
		);
		if (problem) return fail(problem.status, { problem, values });
		redirect(303, event.url.pathname);
	},
	drop: async (event) => {
		const { csrf } = await signedIn(event);
		const { project_id } = read(await event.request.formData(), 'project_id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/collections/{id}/projects/{project_id}', {
				params: { header: csrf, path: { id: event.params.id, project_id } }
			})
		);
		if (problem) return fail(problem.status, { refused: problem });
	},
	remove: async (event) => {
		const { csrf } = await signedIn(event);
		const { problem } = await attempt(
			api(event).DELETE('/v1/collections/{id}', {
				params: { header: csrf, path: { id: event.params.id } }
			})
		);
		if (problem) return fail(problem.status, { refused: problem });
		redirect(303, '/library/collections');
	}
};
