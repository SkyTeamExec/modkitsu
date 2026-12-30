<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import SkinRoom, { type Kept, type Store } from '#lib/skin/SkinRoom.svelte';
	import { action } from '#lib/upload.ts';

	async function get(url: string) {
		const answer = await fetch(url).catch(() => null);
		if (answer?.status === 401) throw new Error('Your session has ended. Reload the page.');
		if (!answer?.ok) throw new Error('Your skins did not arrive. Try again soon.');
		return answer;
	}
	const store: Store = {
		list: async () => ((await (await get('/v1/me/skins')).json()) as { items: Kept[] }).items,
		picture: async ({ url }) => (await get(url)).blob(),
		add: (name, slim, png, edition) => action('add', { name, slim: String(slim), edition, png }),
		player: async (name) => {
			const answer = await fetch(`/settings/skins/player?${new URLSearchParams({ name })}`).catch(() => null);
			if (!answer?.ok) {
				const { message } = (await answer?.json().catch(() => null)) ?? {};
				throw new Error(message ?? 'The skin did not arrive. Try again soon.');
			}
			return {
				name: answer.headers.get('x-skin-name') ?? name,
				slim: answer.headers.get('x-skin-slim') === 'true',
				png: await answer.blob()
			};
		},
		wear: ({ id }) => action('wear', { id }),
		remove: (id) => action('remove', { id }),
		classic: async (url) => (await get(url)).blob(),
		link: ({ url }) => url,
		capes: {
			list: async () => ((await (await get('/v1/me/capes')).json()) as { items: Kept[] }).items,
			picture: async ({ url }) => (await get(url)).blob(),
			add: (name, png) => action('addCape', { name, png }),
			wear: (id) => action('wearCape', { id: id ?? '' }),
			remove: (id) => action('removeCape', { id })
		}
	};
</script>

<Head title="Skins" />

<div class="room">
	<SkinRoom
		{store}
		worn="It is on your profile now"
		seen="Everybody sees yours on your profile, over the skin you wear."
		level={2}
	/>
</div>
<p class="muted">
	Everybody can see the skin you wear on your profile. To wear one in Minecraft: Java Edition, choose it in
	<a href="/launcher">the launcher</a>. Minecraft itself only shows capes that Mojang gave to an account.
</p>
<noscript><p>Skins need JavaScript: they are drawn in your browser.</p></noscript>

<style>
	/* Below the bar that stays at the top. */
	.room {
		--skin-top: 5.5rem;
	}
</style>
