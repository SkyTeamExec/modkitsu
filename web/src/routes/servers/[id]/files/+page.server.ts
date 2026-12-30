import { api } from '#lib/server/api.ts';

export async function load(event) {
	const { server } = await event.parent();
	const path = event.url.searchParams.get('path') ?? '';
	// A node that is away is said on the page, not as an error page.
	const { data, error } = await api(event).GET('/v1/servers/{id}/files', {
		params: { path: { id: event.params.id }, query: { path } }
	});
	return {
		path,
		files: data?.items ?? [],
		problem: data
			? ''
			: ((error as unknown as { detail?: string } | undefined)?.detail ?? 'The files could not be read.'),
		server
	};
}
