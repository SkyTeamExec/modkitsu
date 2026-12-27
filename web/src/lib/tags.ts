import { page } from '$app/state';
import type { Tag } from '#lib/shapes.ts';
import type { ProjectType } from '#lib/content.ts';

// The root layout loads these lists for every page, so no page may return `loaders` or `categories` of
// its own. An entry that an administrator took off its
// list can still be in old versions; it is then called by its id.
const named = (list: Pick<Tag, 'id' | 'name' | 'icon'>[] | undefined, id: string) =>
	list?.find((tag) => tag.id === id);
export const loader = (id: string) => named(page.data.loaders, id);
export const loaderName = (id: string) => loader(id)?.name ?? id;
export const category = (id: string) => named(page.data.categories, id);
export const categoryName = (id: string) => category(id)?.name ?? id;

/** What a list offers for a type of project; everything while no type is chosen. */
export const offered = <T extends Pick<Tag, 'types'>>(list: T[], type: string) =>
	list.filter(({ types }) => !type || !types.length || types.includes(type as ProjectType));

/** A list by the headings its entries stand under, in the order of their first entries. */
export const grouped = <T extends Pick<Tag, 'heading'>>(list: T[]) => [
	...Map.groupBy(list, ({ heading }) => heading)
];
