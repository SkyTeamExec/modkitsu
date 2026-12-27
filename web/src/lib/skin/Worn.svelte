<script lang="ts">
	import { read, readCape } from './picture.ts';
	import type { Pixels } from './skin.ts';
	import SkinView from './SkinView.svelte';
	let { url, slim, cape, name }: { url: string; slim: boolean; cape?: string; name: string } = $props();
	let pixels = $state.raw<Pixels>();
	let cloth = $state.raw<Pixels>();
	$effect(() => {
		fetch(url)
			.then(async (answer) => (pixels = answer.ok ? await read(await answer.blob()) : undefined))
			// A profile without its skin is still a profile.
			.catch((cause) => console.warn('skin', cause));
		if (cape)
			fetch(cape)
				.then(async (answer) => (cloth = answer.ok ? await readCape(await answer.blob()) : undefined))
				.catch((cause) => console.warn('cape', cause));
	});
</script>

<div>
	{#if pixels}<SkinView {pixels} {slim} cape={cloth} label="The skin of {name}" />{/if}
</div>

<style>
	div {
		--tall: 13rem;
		width: 9rem;
		height: 13rem;
	}
</style>
