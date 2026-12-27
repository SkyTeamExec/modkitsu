<script lang="ts">
	import Icon, { type IconName } from '#web/lib/components/Icon.svelte';
	// The picture of a project or an instance. Decorative: its name always stands beside it.
	let {
		src,
		icon = 'modpack',
		size = 'normal'
	}: { src: string; icon?: IconName; size?: 'small' | 'normal' | 'large' | 'big' } = $props();
	let broken = $state('');
</script>

<span class={size}>
	{#if src && broken !== src}
		<img {src} alt="" loading="lazy" decoding="async" onerror={() => (broken = src)} />
	{:else}<Icon name={icon} />{/if}
</span>

<style>
	span {
		display: grid;
		place-items: center;
		flex: none;
		width: 3rem;
		aspect-ratio: 1;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 0.7rem;
		background: var(--ground);
		color: var(--ink-2);
		font-size: 1.5rem;
	}
	.small {
		width: 2.25rem;
		border-radius: 0.55rem;
		font-size: 1.1rem;
	}
	.large {
		width: 4rem;
		border-radius: 0.85rem;
		font-size: 1.9rem;
	}
	.big {
		width: 5rem;
		border-radius: 1rem;
		font-size: 2.4rem;
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
</style>
