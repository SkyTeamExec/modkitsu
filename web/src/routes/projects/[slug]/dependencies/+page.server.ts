import { allVersions, bestVersion } from '#lib/server/projects.ts';

export async function load(event) {
	const { project } = await event.parent();
	const versions = await allVersions(event, project.id);
	const query = event.url.searchParams;
	const version = bestVersion(versions, query.get('game_version') ?? '', query.get('loader') ?? '');
	return { version: version ?? bestVersion(versions, '', '') };
}
