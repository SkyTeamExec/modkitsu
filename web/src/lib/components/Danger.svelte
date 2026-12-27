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
	<div class="body">
		<ul>
			{#each points as point (point)}<li><Icon name="close" />{point}</li>{/each}
		</ul>
		<div>{@render children()}</div>
	</div>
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
	.body {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 1.25rem 2.5rem;
		padding: 1.5rem;
	}
	ul {
		display: grid;
		align-content: start;
		gap: 0.6rem;
		padding: 0;
		list-style: none;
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
