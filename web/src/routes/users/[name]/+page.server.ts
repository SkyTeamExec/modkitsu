import { error, fail, redirect } from '@sveltejs/kit';
import { api, attempt, ok } from '#lib/server/api.ts';
import { cards } from '#lib/server/cards.ts';
import { collections } from '#lib/server/collections.ts';
import { me, signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { name } = event.params;
	if (!/^[\w-]{1,64}$/.test(name)) error(404, 'Not found');
	const person = await ok(api(event).GET('/v1/users/{user}', { params: { path: { user: name } } }));
	// The API also finds an account by its id or other capitals; the page has one address. The name can change.
	if (person.username !== name) redirect(302, `/users/${person.username}`);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const viewer = await me(event);
	const other = !!viewer && 'id' in viewer && viewer.id !== person.id;
	const [projects, kept, friends, skin] = await Promise.all([
		ok(api(event).GET('/v1/projects', { params: { query: { member: person.id, cursor } } })),
		cursor ? null : collections(event, person.id),
		// Without community the page does without the button.
		other
			? api(event)
					.GET('/v1/me/friends')
					.then(
						(answer) => answer.data,
						() => undefined
					)
			: undefined,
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
		/** What the two are to each other; null: nothing to offer. */
		friend: friends ? (friends.items.find((f) => f.user_id === person.id)?.state ?? 'none') : null,
		projects: await cards(event, projects.items),
		// As others see it: the owner is sent the private ones too.
		collections: kept?.filter((c) => c.visibility === 'public') ?? [],
		next: projects.next_cursor
	};
}

export const actions = {
	/** Asks, or accepts who already asked. */
	friend: async (event) => {
		const { csrf } = await signedIn(event);
		const found = await ok(
			api(event).GET('/v1/users/{user}', { params: { path: { user: event.params.name } } })
		);
		const { problem } = await attempt(
			api(event).PUT('/v1/me/friends/{id}', { params: { header: csrf, path: { id: found.id } } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
