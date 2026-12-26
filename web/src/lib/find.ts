import type { components } from '#lib/api/schema.d.ts';

type Found = components['schemas']['searchResults']['items'];

/** Asks the search service from the browser; nothing found if it does not answer. */
export async function search(text: string, signal?: AbortSignal): Promise<Found> {
	try {
		const response = await fetch(`/v1/search?limit=6&q=${encodeURIComponent(text)}`, { signal });
		return response.ok ? (await response.json()).items : [];
	} catch {
		return [];
	}
}

/** What to offer while somebody types the name of a project: its address stands for it. */
export const findProjects = async (text: string, signal: AbortSignal) =>
	// A pasted link needs no suggestion.
	(text.includes('/') ? [] : await search(text, signal)).map(({ slug, title }) => ({
		value: slug,
		label: `${title} (${slug})`
	}));
