<script lang="ts">
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import SkinRoom, { type Store } from '#web/lib/skin/SkinRoom.svelte';
	import { api } from './api.ts';
	import { act, app } from './state.svelte.ts';

	const bytes = async (png: Blob) => [...new Uint8Array(await png.arrayBuffer())];
	const store: Store = {
		list: () => api.skins(),
		picture: async ({ url }) => new Blob([await api.skinPicture({ url })]),
		add: async (name, slim, png) => api.addSkin({ name, slim, png: await bytes(png) }),
		// On the site for everybody to see, and in the game for whoever plays from here.
		wear: async ({ id, slim }, png) => {
			await api.wear({ id });
			if (app.players?.active) await api.wearInGame({ png: await bytes(png), slim });
		},
		remove: (id) => api.deleteSkin({ id })
	};
</script>

{#if app.me}
	<SkinRoom
		{store}
		worn={app.players?.active ? 'You wear it now, in the game too' : 'You wear it on ModKitsu now'}
	/>
{:else}
	<div class="stack">
		<h1>Skins</h1>
		<EmptyState title="Sign in to keep skins">
			<p>Your ModKitsu account keeps them, so you find them on the site and on every computer.</p>
			<button
				type="button"
				class="primary"
				disabled={app.busy.site}
				onclick={() => act('site', async () => (app.me = await api.modkitsuSignIn()))}
			>
				{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
			</button>
		</EmptyState>
	</div>
{/if}
