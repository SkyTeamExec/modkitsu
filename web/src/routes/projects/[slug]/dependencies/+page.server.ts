import { bestVersion } from '#lib/content.ts';
import { api } from '#lib/server/api.ts';
import { allVersions, listed, part } from '#lib/server/projects.ts';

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
		users: users?.items.map(listed) ?? null,
		next: users?.next_cursor ?? null
	};
}
