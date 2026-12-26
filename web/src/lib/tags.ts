import { page } from '$app/state';
import type { Tag } from '#lib/server/tags.ts';
import type { ProjectType } from '#lib/content.ts';

// The root layout loads these lists for every page, so no page may return `loaders` or `categories` of
// its own. An entry that an administrator took off its
// list can still be in old versions; it is then called by its id.
const named = (list: Tag[] | undefined, id: string) => list?.find((tag) => tag.id === id);
export const loader = (id: string) => named(page.data.loaders, id);
export const loaderName = (id: string) => loader(id)?.name ?? id;
export const categoryName = (id: string) => named(page.data.categories, id)?.name ?? id;

/** What a list offers for a type of project; everything while no type is chosen. */
export const offered = <T extends Pick<Tag, 'types'>>(list: T[], type: string) =>
	list.filter(({ types }) => !type || !types.length || types.includes(type as ProjectType));
