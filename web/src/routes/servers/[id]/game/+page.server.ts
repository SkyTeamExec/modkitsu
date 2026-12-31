import { parse } from '#lib/properties.ts';
import { api } from '#lib/server/api.ts';

export async function load(event) {
	const { server } = await event.parent();
	const may = (permission: string) => !!server.permissions?.includes(permission);
	// Without the file, as the node is away or it was not made yet, there is what was set here.
	const file = may('file.read')
		? await api(event)
				.GET('/v1/servers/{id}/files/content', {
					params: { path: { id: server.id }, query: { path: 'server.properties' } },
					parseAs: 'text'
				})
				.catch(() => undefined)
		: undefined;
	const set = parse(
		Object.entries(server.properties)
			.map((line) => line.join('='))
			.join('\n')
	);
	return { read: !!file?.response.ok, values: file?.response.ok ? parse(String(file.data ?? '')) : set };
}
