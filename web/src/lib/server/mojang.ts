// The skin that a player of Java Edition wears, from Mojang's own servers.
const NAMES = 'https://api.mojang.com/users/profiles/minecraft/';
const PROFILES = 'https://sessionserver.mojang.com/session/minecraft/profile/';
const TEXTURES = 'https://textures.minecraft.net/texture/';

type Found = { name: string; slim: boolean; png: ArrayBuffer } | { problem: string };

export async function playerSkin(name: string, fetch: typeof globalThis.fetch): Promise<Found> {
	const unknown = { problem: 'No player of Java Edition has that name.' };
	// It becomes part of an address.
	if (!/^\w{1,16}$/.test(name)) return unknown;
	const ask = async (url: string) => {
		const answer = await fetch(url, { signal: AbortSignal.timeout(8000) });
		if (answer.status === 404 || answer.status === 204) return null;
		if (!answer.ok) throw new Error(`${url} answered ${answer.status}`);
		return answer;
	};
	const who = (await (await ask(NAMES + name))?.json()) as { id: string; name: string } | undefined;
	if (!who || !/^[0-9a-f]{32}$/.test(who.id)) return unknown;
	const profile = (await (await ask(PROFILES + who.id))?.json()) as
		{ properties: { name: string; value: string }[] } | undefined;
	const value = profile?.properties.find((p) => p.name === 'textures')?.value;
	const skin = value
		? (JSON.parse(atob(value)) as { textures: { SKIN?: { url: string; metadata?: { model?: string } } } })
				.textures.SKIN
		: undefined;
	const url = skin?.url.replace(/^http:/, 'https:');
	if (!skin || !url?.startsWith(TEXTURES)) return { problem: `${who.name} wears a default skin.` };
	const picture = await ask(url);
	if (!picture) return { problem: `${who.name} wears a default skin.` };
	const png = await picture.arrayBuffer();
	if (png.byteLength > 128 << 10) throw new Error('a skin is not that large');
	return { name: who.name, slim: skin.metadata?.model === 'slim', png };
}
