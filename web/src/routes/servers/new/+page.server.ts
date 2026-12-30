import { api } from '#lib/server/api.ts';
import { member, ok, platformOpen } from '#lib/server/fleet.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const { csrf, twoFactor } = await member(event);
	if (!(await platformOpen(event))) error(404, 'Not found');
	const [nodes, loaders] = await Promise.all([
		ok(api(event).GET('/v1/nodes', { params: { query: { limit: 100 } } })),
		ok(api(event).GET('/v1/loaders'))
	]);
	const loader = event.url.searchParams.get('loader') ?? 'paper';
	const versions = await ok(
		api(event).GET('/v1/loaders/{id}/versions', { params: { path: { id: loader } } })
	);
	return {
		csrf,
		twoFactor,
		nodes: nodes.items,
		loaders: loaders.items,
		loader,
		versions: versions.items.filter((v) => v.stable).map((v) => v.id)
	};
}
