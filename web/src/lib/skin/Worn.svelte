<script lang="ts">
	import { read } from './picture.ts';
	import type { Pixels } from './skin.ts';
	import SkinView from './SkinView.svelte';
	let { url, slim, name }: { url: string; slim: boolean; name: string } = $props();
	let pixels = $state.raw<Pixels>();
	$effect(() => {
		fetch(url)
			.then(async (answer) => (pixels = answer.ok ? await read(await answer.blob()) : undefined))
			// A profile without its skin is still a profile.
			.catch((cause) => console.warn('skin', cause));
	});
</script>

<div>
	{#if pixels}<SkinView {pixels} {slim} label="The skin of {name}" />{/if}
</div>

<style>
	div {
		--tall: 13rem;
		width: 9rem;
		height: 13rem;
	}
</style>
