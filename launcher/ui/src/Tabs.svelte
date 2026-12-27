<script lang="ts" generics="Name extends string">
	import { glide } from '#web/lib/motion.ts';
	let {
		label,
		tabs,
		at = $bindable()
	}: { label: string; tabs: [name: Name, text: string, count?: number][]; at: Name } = $props();
	const slide = glide();
</script>

<nav aria-label={label}>
	{#each tabs as [name, text, count] (name)}
		<button type="button" aria-current={at === name ? 'page' : undefined} onclick={() => (at = name)}>
			{text}{#if count}<b>{count}</b>{/if}{#if at === name}<span {@attach slide}></span>{/if}
		</button>
	{/each}
</nav>

<style>
	nav {
		display: flex;
		/* Only sideways: the line under the open tab is not to be scrolled to. */
		overflow: auto hidden;
		border-bottom: 1px solid var(--line);
	}
	button {
		position: relative;
		gap: 0;
		padding: 0 0.9rem 3px;
		border: 0;
		border-radius: 0.6rem 0.6rem 0 0;
		background: none;
		color: var(--ink-2);
		font-weight: 400;
	}
	button:hover {
		color: var(--ink);
	}
	button[aria-current] {
		color: var(--ink);
		font-weight: 500;
	}
	button:focus-visible {
		outline-offset: -3px;
	}
	span {
		position: absolute;
		inset: auto 0 0;
		border-bottom: 3px solid var(--accent);
		transform-origin: left;
	}
	b {
		margin-inline-start: 0.45rem;
		color: var(--ink-2);
		font-size: 0.8rem;
		font-weight: 500;
	}
</style>
