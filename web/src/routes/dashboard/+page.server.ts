import { api, ok } from '#lib/server/api.ts';
import { picture } from '#lib/server/images.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/me/projects', { params: { query: { cursor } } })
	);
	return {
		projects: items.map(({ id, slug, title, type, visibility, icon, updated_at }) => ({
			...{ id, slug, title, type, visibility, updated_at },
			icon: picture(icon, 'icon')
		})),
		next: next_cursor
	};
}
