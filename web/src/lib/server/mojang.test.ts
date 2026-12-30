import { expect, test } from 'bun:test';
import { playerSkin } from './mojang.ts';

const id = 'a'.repeat(32);
const world = (url: string, model?: string) =>
	(async (asked: string) => {
		if (asked.endsWith('/minecraft/Kit')) return Response.json({ id, name: 'Kit' });
		if (asked.endsWith(`/profile/${id}`)) {
			const textures = { SKIN: { url, ...(model && { metadata: { model } }) } };
			return Response.json({ properties: [{ name: 'textures', value: btoa(JSON.stringify({ textures })) }] });
		}
		if (asked === 'https://textures.minecraft.net/texture/1') return new Response('png');
		return new Response('', { status: 404 });
	}) as typeof fetch;

test('the skin of a player comes with its arms', async () => {
	const found = await playerSkin('Kit', world('http://textures.minecraft.net/texture/1', 'slim'));
	expect(found).toMatchObject({ name: 'Kit', slim: true });
});

test('no address of another host is followed, and no name becomes part of one', async () => {
	expect(await playerSkin('Kit', world('https://elsewhere.example/1'))).toEqual({
		problem: 'Kit wears a default skin.'
	});
	const never = (() => {
		throw new Error('asked');
	}) as unknown as typeof fetch;
	expect(await playerSkin('../x', never)).toHaveProperty('problem');
	expect(await playerSkin('Nobody', world(''))).toHaveProperty('problem');
});
