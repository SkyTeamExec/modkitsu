import { api } from '#lib/server/api.ts';
import { listed } from '#lib/server/projects.ts';

export async function load(event) {
	try {
		const { data } = await api(event).GET('/v1/search', { params: { query: { sort: 'updated', limit: 8 } } });
		return { recent: data?.items.map(listed) ?? null };
	} catch (cause) {
		console.error('search unavailable', cause);
		return { recent: null };
	}
}
