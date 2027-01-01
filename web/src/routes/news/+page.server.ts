import { posts } from '#lib/server/news.ts';

export const load = async (event) => ({ posts: await posts(event) });
