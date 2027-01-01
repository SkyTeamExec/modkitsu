<script lang="ts" generics="T extends string">
	import { glide } from '#lib/motion.ts';
	// A few ways to look at the same list, here on the page. For pages of their own there is Switch.
	type Props = { label: string; value: T; options: [value: T, text: string, count?: number][] };
	let { label, value = $bindable(), options }: Props = $props();
	const slide = glide();
</script>

<div role="group" aria-label={label}>
	{#each options as [to, text, count] (to)}
		<button type="button" aria-pressed={value === to} onclick={() => (value = to)}>
			{#if value === to}<i {@attach slide}></i>{/if}
			{text}{#if count}<b>{count}</b>{/if}
		</button>
	{/each}
</div>

<style>
	div {
		display: inline-flex;
		flex-wrap: wrap;
		justify-content: center;
		justify-self: center;
		gap: 0.15rem;
		padding: 0.25rem;
		border: 1px solid var(--line);
		border-radius: 2rem;
		background: var(--panel);
	}
	button {
		position: relative;
		isolation: isolate;
		min-height: 2.5rem;
		padding: 0 1rem;
		border: 0;
		border-radius: 2rem;
		background: none;
		box-shadow: none;
		white-space: nowrap;
	}
	[aria-pressed='true'] {
		color: var(--on-accent);
		font-weight: 500;
	}
	i {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 2rem;
		background: var(--accent);
		transform-origin: 0 0;
	}
	b {
		min-width: 1.4rem;
		margin-left: 0.4rem;
		padding: 0 0.35rem;
		border-radius: 1rem;
		background: var(--hover);
		color: var(--ink);
		font-size: 0.8rem;
		font-weight: 600;
	}
	@media (max-width: 30rem) {
		button {
			padding-inline: 0.5rem;
			font-size: var(--small);
		}
		b {
			min-width: 1.2rem;
			margin-left: 0.25rem;
			padding-inline: 0.25rem;
		}
	}
</style>
