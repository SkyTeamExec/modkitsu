import type { RequestEvent } from '@sveltejs/kit';
import { api } from '#lib/server/api.ts';
import { part } from '#lib/server/projects.ts';

/** The published posts, newest first; null while they cannot be asked for. */
export const posts = async (event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>) =>
	(await part('catalog', api(event).GET('/v1/news')))?.items ?? null;
