<script lang="ts">
	import type { Snippet } from 'svelte';
	import Icon from './Icon.svelte';
	// The end of something: what is lost, point by point, and then the form that does it.
	let {
		title,
		lead,
		points,
		children
	}: { title: string; lead: string; points: string[]; children: Snippet } = $props();
	const id = $props.id();
</script>

<section aria-labelledby={id}>
	<header>
		<span><Icon name="warning" /></span>
		<div>
			<h2 {id}>{title}</h2>
			<p>{lead}</p>
		</div>
	</header>
	<ul>
		{#each points as point (point)}<li><Icon name="close" />{point}</li>{/each}
	</ul>
	<footer>{@render children()}</footer>
</section>

<style>
	section {
		overflow: hidden;
		border: 2px solid var(--alarm);
		border-radius: var(--radius-lg);
		background: var(--surface);
		overflow-wrap: anywhere;
	}
	header {
		display: flex;
		align-items: center;
		gap: 1rem;
		padding: 1rem 1.5rem;
		border-bottom: 2px solid var(--alarm);
		background: light-dark(
			color-mix(in oklab, var(--alarm) 14%, var(--surface)),
			color-mix(in oklab, var(--alarm) 34%, var(--surface))
		);
	}
	header span {
		display: grid;
		flex: none;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: 0.8rem;
		background: var(--alarm);
		color: #fff;
		font-size: 1.6rem;
	}
	header p {
		font-weight: 500;
	}
	ul {
		display: grid;
		gap: 0.6rem;
		padding: 1.25rem 1.5rem;
		list-style: none;
	}
	/* The button stands where a dialog has its own: at the end, below what it does. */
	footer {
		display: flex;
		justify-content: flex-end;
		padding: 1rem 1.5rem;
		border-top: 1px solid var(--line);
	}
	footer > :global(form) {
		display: flex;
		flex-wrap: wrap;
		flex: 1;
		align-items: end;
		justify-content: flex-end;
		gap: 1rem;
	}
	/* A field to confirm with takes the room that is left. */
	footer > :global(form > :has(input)) {
		flex: 1 1 14rem;
		max-width: 26rem;
		margin-inline-end: auto;
	}
	li {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 0.7rem;
	}
	li > :global(svg) {
		margin-top: 0.3rem;
		color: var(--bad);
	}
</style>
