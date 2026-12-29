import { error, redirect } from '@sveltejs/kit';
import { api, ok } from '#lib/server/api.ts';
import { cards } from '#lib/server/cards.ts';
import { collections } from '#lib/server/collections.ts';
import { me } from '#lib/server/session.ts';

export async function load(event) {
	const { name } = event.params;
	if (!/^[\w-]{1,64}$/.test(name)) error(404, 'Not found');
	const person = await ok(api(event).GET('/v1/users/{user}', { params: { path: { user: name } } }));
	// The API also finds an account by its id or other capitals; the page has one address. The name can change.
	if (person.username !== name) redirect(302, `/users/${person.username}`);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const [projects, kept, viewer, skin] = await Promise.all([
		ok(api(event).GET('/v1/projects', { params: { query: { member: person.id, cursor } } })),
		cursor ? null : collections(event, person.id),
		me(event),
		// Most have none, and the page does without.
		cursor
			? null
			: api(event)
					.GET('/v1/users/{user}/skin', { params: { path: { user: person.id } } })
					.then(
						(answer) => answer.data,
						() => null
					)
	]);
	return {
		person: { ...person, name: person.display_name || person.username },
		skin: skin ?? null,
		own: !!viewer && 'id' in viewer && viewer.id === person.id,
		projects: await cards(event, projects.items),
		// As others see it: the owner is sent the private ones too.
		collections: kept?.filter((c) => c.visibility === 'public') ?? [],
		next: projects.next_cursor
	};
}
