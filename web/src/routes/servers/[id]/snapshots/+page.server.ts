import { api } from '#lib/server/api.ts';

export async function load(event) {
	const { data, error } = await api(event).GET('/v1/servers/{id}/snapshots', {
		params: { path: { id: event.params.id } }
	});
	// A node that is away is said on the page, not as an error page.
	return {
		list: data && { ...data, items: data.items.map((s) => ({ ...s, id: s.name })) },
		problem: data
			? ''
			: ((error as unknown as { detail?: string } | undefined)?.detail ?? 'The snapshots could not be read.')
	};
}
