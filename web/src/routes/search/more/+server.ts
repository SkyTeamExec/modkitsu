import { json } from '@sveltejs/kit';
import { find } from '#lib/server/search.ts';

/** What the search page fetches when somebody reaches the end of its list. */
export async function GET(event) {
	const { items, next, problem } = await find(event);
	return json({ items, next }, { status: problem ? 503 : 200 });
}
