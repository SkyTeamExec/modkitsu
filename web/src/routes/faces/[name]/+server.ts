import { api } from '#lib/server/api.ts';
import { playerSkin } from '#lib/server/mojang.ts';
import { error } from '@sveltejs/kit';

// The skin of somebody who plays on a server, by the name they have there. On a server that takes
// any account the name is ModKitsu's first; on one of Microsoft accounts it is Mojang's only.
const kept = new Map<string, { until: number; png: ArrayBuffer | null }>();
const MOST = 2000;

export async function GET(event) {
	const { name } = event.params;
	const microsoft = event.url.searchParams.get('accounts') === 'microsoft';
	if (!/^\w{1,32}$/.test(name)) error(404, 'No such player');
	const key = `${microsoft} ${name.toLowerCase()}`;
	let found = kept.get(key);
	if (!found || found.until < Date.now()) {
		const png = (microsoft ? null : await ours(event, name)) ?? (await mojangs(event, name));
		found = { until: Date.now() + 600_000, png };
		if (kept.size >= MOST) kept.delete(kept.keys().next().value!);
		kept.set(key, found);
	}
	const cache = { 'cache-control': 'public, max-age=600' };
	if (!found.png) return new Response(null, { status: 404, headers: cache });
	return new Response(found.png, { headers: { 'content-type': 'image/png', ...cache } });
}

async function ours(event: Parameters<typeof GET>[0], user: string) {
	const { data: who } = await api(event).GET('/v1/users/{user}', { params: { path: { user } } });
	if (!who) return null;
	const at = { params: { path: { user: who.id } } };
	const { data: worn } = await api(event).GET('/v1/users/{user}/skin', at);
	const id = worn?.url.split('/').at(-1);
	if (!id) return null;
	const { data } = await api(event).GET('/v1/users/{user}/skins/{id}', {
		params: { path: { user: who.id, id } },
		parseAs: 'arrayBuffer'
	});
	return (data as ArrayBuffer | undefined) ?? null;
}

async function mojangs(event: Parameters<typeof GET>[0], name: string) {
	const found = await playerSkin(name, event.fetch).catch(() => null);
	return found && 'png' in found ? found.png : null;
}
