import { error } from '@sveltejs/kit';
import { bestVersion, newestFirst } from '#lib/content.ts';
import { outside } from '#lib/server/images.ts';
import { markdown } from '#lib/server/markdown.ts';
import { allVersions } from '#lib/server/projects.ts';

export async function load(event) {
	const { project } = await event.parent();
	const versions = await allVersions(event, project.id);
	const published = versions.filter((v) => v.status === 'published');
	const query = event.url.searchParams;
	const id = query.get('version');
	const chosen = { game_version: query.get('game_version') ?? '', loader: query.get('loader') ?? '' };
	const version = id
		? versions.find((v) => v.id === id)
		: bestVersion(published, chosen.game_version, chosen.loader);
	if (id && !version) error(404, 'Not found');
	return {
		chosen,
		/** One version was asked for by name, so there is nothing to choose. */
		asked: !!id,
		version,
		changelog: version ? markdown(version.changelog_md, outside) : '',
		gameVersions: newestFirst([...new Set(published.flatMap((v) => v.game_versions))]),
		offers: [...new Set(published.flatMap((v) => v.loaders))].sort()
	};
}
