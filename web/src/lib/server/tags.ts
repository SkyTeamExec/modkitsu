import { api } from '#lib/server/api.ts';
import { kept } from '#lib/server/kept.ts';
import { part } from '#lib/server/projects.ts';
import { byAge } from '#lib/content.ts';
import type { components } from '#lib/api/schema.d.ts';

export type Tag = components['schemas']['tag'];

const lists = kept<Tag[]>([], async (event) => (await part('catalog', api(event).GET('/v1/tags')))?.items);
export const forgetTags = lists.forget;

/** One of the lists that administrators manage, in the order to show it. */
export async function tags(event: Parameters<typeof lists.get>[0], kind: Tag['kind']): Promise<Tag[]> {
	const items = (await lists.get(event)).filter((tag) => tag.kind === kind);
	// The others come in order.
	return kind === 'game_version' ? items.sort((a, b) => a.position - b.position || byAge(a.id, b.id)) : items;
}
