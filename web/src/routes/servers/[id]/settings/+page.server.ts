import { api } from '#lib/server/api.ts';

export async function load(event) {
	const { server } = await event.parent();
	const own = server.game_version;
	if (!server.permissions?.includes('startup')) return { versions: [own] };
	// Without the list the rest of the page still works.
	const { data } = await api(event)
		.GET('/v1/loaders/{id}/versions', { params: { path: { id: server.loader } } })
		.catch(() => ({ data: undefined }));
	const versions = (data?.items ?? []).filter((v) => v.stable || v.id === own).map((v) => v.id);
	return { versions: versions.includes(own) ? versions : [own, ...versions] };
}
