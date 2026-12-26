import type { Season } from '#lib/season.ts';
import { api } from '#lib/server/api.ts';
import { kept } from '#lib/server/kept.ts';
import { part } from '#lib/server/projects.ts';

/** What the pages are dressed as, by an administrator's choice. */
export const season = kept<Season>(
	'none',
	async (event) => (await part('catalog', api(event).GET('/v1/season')))?.season
);
