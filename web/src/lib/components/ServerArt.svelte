<script lang="ts">
	import { loaded } from '#lib/images.ts';
	import Banner from './Banner.svelte';
	// The icon or banner of a server. Without one, or when it does not load, a landscape is drawn from its
	// id, so that it looks the same everywhere.
	type Props = { kind: 'icon' | 'banner'; id: string; name: string; src: string };
	let { kind, id, name, src }: Props = $props();
	let failed = $state('');
</script>

<!-- Decorative: the name always stands beside it. -->
<span class={kind} aria-hidden="true">
	{#if src && src !== failed}
		<img {src} alt="" decoding="async" {@attach loaded(undefined, () => (failed = src))} />
	{:else}
		<Banner seed={id} />
		{#if kind === 'icon'}<b>{([...name][0] ?? '?').toUpperCase()}</b>{/if}
	{/if}
</span>

<style>
	span {
		position: relative;
		display: block;
		overflow: hidden;
		width: 100%;
		height: 100%;
	}
	.icon {
		flex: none;
		width: var(--size, 3.75rem);
		height: var(--size, 3.75rem);
		border-radius: calc(var(--size, 3.75rem) / 5.5);
		background: var(--marker);
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	b {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		background: rgb(10 22 30 / 0.35);
		color: #fff;
		font-size: calc(var(--size, 3.75rem) / 2);
		font-weight: 600;
		line-height: 1;
	}
</style>
