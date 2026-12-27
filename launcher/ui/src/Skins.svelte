<script lang="ts">
	import Capes, { type Cape } from '#web/lib/skin/Capes.svelte';
	import { readCape } from '#web/lib/skin/picture.ts';
	import SkinRoom, { type Store } from '#web/lib/skin/SkinRoom.svelte';
	import { api } from './api.ts';
	import { enter } from './kit/pages.svelte.ts';
	import { act, app } from './state.svelte.ts';

	const bytes = async (png: Blob) => [...new Uint8Array(await png.arrayBuffer())];
	const picture = async (url: string) => new Blob([await api.skinPicture({ url })]);
	// The skins everybody has at first. They are Mojang's, so they come from there and are not in here.
	const mojang = 'https://textures.minecraft.net/texture/';
	const classics = [
		{
			name: 'Steve',
			slim: false,
			url: `${mojang}31f477eb1a7beee631c2ca64d06f8f68fa93a3386d04452ab27f43acdf1b60cb`
		},
		{
			name: 'Alex',
			slim: true,
			url: `${mojang}46acd06e8483b176e8ea39fc12fe105eb3a2a4970f5100057e9d84d4b60bdfa7`
		}
	];
	const store: Store = {
		list: async () => (app.me ? api.skins() : []),
		picture: ({ url }) => picture(url),
		classics: () =>
			Promise.all(classics.map(async ({ name, slim, url }) => ({ name, slim, png: await picture(url) }))),
		add: async (name, slim, png) => api.addSkin({ name, slim, png: await bytes(png) }),
		// On the site for everybody to see, and in the game for whoever plays from here.
		wear: async ({ id, slim }, png) => {
			await api.wear({ id });
			if (app.players?.active) await api.wearInGame({ png: await bytes(png), slim });
		},
		remove: (id) => api.deleteSkin({ id }),
		// The site's own calls, which kit/bridge.ts hands to the core.
		capes: {
			list: async () => (await ask('GET', '')).json().then(({ items }) => items),
			picture: ({ url }) => picture(url),
			add: (name, png) => ask('POST', `?${new URLSearchParams({ name })}`, png),
			wear: (id) =>
				id ? ask('PUT', '/active', JSON.stringify({ id }), 'application/json') : ask('DELETE', '/active'),
			remove: (id) => ask('DELETE', `/${id}`)
		}
	};
	async function ask(method: string, path: string, body?: BodyInit, type = 'image/png') {
		const answer = await fetch(`/v1/me/capes${path}`, {
			method,
			...(body && { body, headers: { 'content-type': type } })
		});
		if (answer.ok) return answer;
		const { detail } = await answer.json().catch(() => ({}));
		throw new Error(detail ? `ModKitsu refused: ${detail}.` : 'Your capes did not arrive. Try again soon.');
	}

	// Those of Mojang, which are all that the game itself shows.
	let player = $derived(app.players?.all.find((a) => a.uuid === app.players?.active));
	let given = $state.raw<Cape[]>([]);
	$effect(() => {
		const capes = player?.capes ?? [];
		Promise.all(capes.map(async (c) => ({ ...c, pixels: await readCape(await picture(c.url)) }))).then(
			(all) => (given = all),
			(cause) => console.warn('capes', cause)
		);
	});
	const wear = (cape: Cape | null) =>
		act('cape', async () => {
			app.players = await api.capeInGame({ id: cape?.id ?? null });
		});
</script>

{#snippet signIn()}
	<div class="row">
		<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
			{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
		</button>
		<p class="muted">Then you can wear, draw and upload skins.</p>
	</div>
{/snippet}

<!-- Somebody else's skins are other skins. -->
{#key app.me?.id}
	<SkinRoom
		{store}
		locked={app.me ? undefined : signIn}
		seen="Others see yours on your ModKitsu profile, over the skin you wear."
		worn={app.players?.active ? 'You wear it now, in the game too' : 'You wear it on ModKitsu now'}
	/>
{/key}
{#if player}
	<section class="stack game">
		<h2>Cape in the game</h2>
		{#if player.capes.length}
			<p class="muted">Minecraft shows the capes that Mojang gave to {player.name}.</p>
			<Capes capes={given} label="Cape in the game" disabled={app.busy.cape} onwear={wear} />
		{:else}
			<p class="muted">
				Minecraft only shows capes that Mojang gave to an account, for example at events. {player.name} has none.
			</p>
		{/if}
	</section>
{/if}

<style>
	.game {
		margin-top: 2rem;
	}
</style>
