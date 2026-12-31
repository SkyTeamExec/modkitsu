<script lang="ts">
	import { page } from '$app/state';
	import { loaded } from '#lib/images.ts';
	import Avatar from './Avatar.svelte';
	// The launcher has these pictures only from the site, so the address is a whole one.
	// The face of a player's skin, cut out of the picture of the whole skin, with the hat over it.
	type Props = { name: string; microsoft?: boolean };
	let { name, microsoft = false }: Props = $props();
	let src = $derived(`${page.url.origin}/faces/${name}${microsoft ? '?accounts=microsoft' : ''}`);
	let failed = $state('');
	let drawn = $state('');
	let hat = $state(false);
	function came({ naturalWidth, naturalHeight }: HTMLImageElement) {
		drawn = src;
		// Skins of the first kind, half as high, often have the place of the hat filled with black.
		hat = naturalWidth === naturalHeight;
	}
</script>

{#if failed !== src}
	<!-- Asks for it, and says whether there is one. -->
	<img {src} alt="" hidden {@attach loaded(came, () => (failed = src))} />
{/if}
{#if drawn === src}
	<span aria-hidden="true" style:--skin="url('{src}')">
		<i></i>{#if hat}<i class="hat"></i>{/if}
	</span>
{:else}
	<Avatar {name} />
{/if}

<style>
	span {
		--of: var(--face, 2.25rem);
		position: relative;
		display: inline-block;
		flex: none;
		width: var(--of);
		height: var(--of);
		overflow: hidden;
		border-radius: calc(var(--of) / 7);
	}
	/* A skin is eight faces wide; the face is the second of the second row. */
	i {
		position: absolute;
		inset: 0;
		background: var(--skin) calc(var(--of) * -1) calc(var(--of) * -1) / calc(var(--of) * 8) auto no-repeat;
		image-rendering: pixelated;
	}
	.hat {
		background-position-x: calc(var(--of) * -5);
	}
</style>
