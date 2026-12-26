import { error, fail, redirect } from '@sveltejs/kit';
import type { ProjectType } from '#lib/content.ts';
import { api, attempt, type Problem } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { admin } from '#lib/server/session.ts';
import { forgetTags, tags, type Tag } from '#lib/server/tags.ts';

/** The lists by their address. */
const kinds: Record<string, Tag['kind']> = {
	loaders: 'loader',
	versions: 'game_version',
	categories: 'category',
	disclosures: 'disclosure'
};

export async function load(event) {
	await admin(event);
	const kind = kinds[event.params.list];
	if (!kind) error(404, 'Not found');
	// Whoever edits a list must see it as it is.
	forgetTags();
	const items = await tags(event, kind);
	const asked = event.url.searchParams;
	const editing = items.find((tag) => tag.id === asked.get('edit'));
	return { kind, items, editing, asked: !!editing || asked.has('new') };
}

export const actions = {
	save: async (event) => {
		const { csrf } = await admin(event);
		const kind = kinds[event.params.list]!;
		const form = await event.request.formData();
		const names = ['was', 'id', 'name', 'heading', 'description', 'icon', 'position'] as const;
		const values = { ...read(form, ...names), types: form.getAll('types') as ProjectType[] };
		// Only versions are called what they are; the id of the others can come from their name.
		const id =
			values.id ||
			values.name
				.toLowerCase()
				.replace(/[^a-z0-9]+/g, '-')
				.replace(/^-|-$/g, '');
		const refuse = (problem: Problem) => fail(problem.status, { problem, values });
		if (!/^\d{1,5}$/.test(values.position || '0'))
			return refuse({ status: 422, code: 'invalid_position', detail: 'Write a number from 0 to 10000.' });
		const { heading, description, icon, types } = values;
		const body = {
			...{ id, name: values.name || id, heading, description, icon, types, position: Number(values.position) }
		};
		const { problem } = await attempt(
			values.was
				? api(event).PATCH('/v1/tags/{kind}/{tag_id}', {
						params: { header: csrf, path: { kind, tag_id: values.was } },
						body
					})
				: api(event).POST('/v1/tags', { params: { header: csrf }, body: { kind, ...body } })
		);
		if (problem) return refuse(problem);
		forgetTags();
		redirect(303, event.url.pathname);
	},
	remove: async (event) => {
		const { csrf } = await admin(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			api(event).DELETE('/v1/tags/{kind}/{tag_id}', {
				params: { header: csrf, path: { kind: kinds[event.params.list]!, tag_id: id } }
			})
		);
		forgetTags();
		if (problem) return fail(problem.status, { removal: problem });
	}
};
