import { error, redirect } from '@sveltejs/kit';
import { api, ok } from '#lib/server/api.ts';
import { listed } from '#lib/server/projects.ts';
import { me } from '#lib/server/session.ts';

export async function load(event) {
	const { name } = event.params;
	if (!/^[\w-]{1,64}$/.test(name)) error(404, 'Not found');
	const person = await ok(api(event).GET('/v1/users/{user}', { params: { path: { user: name } } }));
	// The API also finds an account by its id; the page has one address.
	if (person.username !== name) redirect(301, `/users/${person.username}`);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const [projects, viewer] = await Promise.all([
		ok(api(event).GET('/v1/projects', { params: { query: { member: person.id, cursor } } })),
		me(event)
	]);
	return {
		person: { ...person, name: person.display_name || person.username },
		own: !!viewer && 'id' in viewer && viewer.id === person.id,
		projects: projects.items.map(listed),
		next: projects.next_cursor
	};
}
