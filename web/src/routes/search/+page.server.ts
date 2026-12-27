import { find } from '#lib/server/search.ts';
import { tags } from '#lib/server/tags.ts';

export async function load(event) {
	const [found, versions] = await Promise.all([find(event, true), tags(event, 'game_version')]);
	return { ...found, versions: versions.map(({ id, name }) => ({ id, name })) };
}
