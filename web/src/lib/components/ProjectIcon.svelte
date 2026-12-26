<script lang="ts">
	import type { ProjectType } from '#lib/content.ts';
	import type { Picture as Source } from '#lib/server/images.ts';
	import Icon from './Icon.svelte';
	import Picture from './Picture.svelte';
	let { icon, type }: { icon: Source | null; type: ProjectType } = $props();
</script>

<span class="project-icon">
	{#if icon}<Picture src={icon} alt="" width={96} height={96} />{:else}<Icon name={type} />{/if}
</span>

<style>
	span {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--size, 3rem);
		aspect-ratio: 1;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--ground);
		color: var(--ink-2);
		font-size: calc(var(--size, 3rem) / 2);
	}
	span :global(img) {
		width: 100%;
		height: 100%;
	}
</style>
