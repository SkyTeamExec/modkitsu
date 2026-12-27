<script lang="ts">
	import SkinRoom, { type Store } from '#web/lib/skin/SkinRoom.svelte';
	import { api } from './api.ts';
	import { enter } from './kit/pages.svelte.ts';
	import { app } from './state.svelte.ts';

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
		remove: (id) => api.deleteSkin({ id })
	};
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
		worn={app.players?.active ? 'You wear it now, in the game too' : 'You wear it on ModKitsu now'}
	/>
{/key}
