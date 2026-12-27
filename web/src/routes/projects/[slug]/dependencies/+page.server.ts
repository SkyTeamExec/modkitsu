import { bestVersion } from '#lib/content.ts';
import { api } from '#lib/server/api.ts';
import { cards } from '#lib/server/cards.ts';
import { allVersions, part } from '#lib/server/projects.ts';

export async function load(event) {
	const { project } = await event.parent();
	const query = event.url.searchParams;
	const [versions, users] = await Promise.all([
		allVersions(event, project.id),
		part(
			'catalog',
			api(event).GET('/v1/projects', {
				params: { query: { depends_on: project.id, cursor: query.get('cursor') ?? undefined } }
			})
		)
	]);
	const version = bestVersion(versions, query.get('game_version') ?? '', query.get('loader') ?? '');
	return {
		version: version ?? bestVersion(versions, '', ''),
		users: users && (await cards(event, users.items)),
		next: users?.next_cursor ?? null
	};
}
