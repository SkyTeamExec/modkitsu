<script lang="ts">
	import type { Snippet } from 'svelte';
	// Names and values under a heading. `children` adds what is no plain fact.
	let {
		title,
		facts,
		children
	}: { title: string; facts: [name: string, value: string][]; children?: Snippet } = $props();
	const id = $props.id();
</script>

<section class="panel" aria-labelledby={id}>
	<h2 {id}>{title}</h2>
	{@render children?.()}
	<dl>
		{#each facts as [name, value] (name)}
			<div>
				<dt>{name}</dt>
				<dd>{value}</dd>
			</div>
		{/each}
	</dl>
</section>

<style>
	section {
		display: grid;
		align-content: start;
		gap: 0.75rem;
		padding: 1.25rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	dl div {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.5rem 0;
	}
	dl div + div {
		border-top: 1px solid var(--line);
	}
	dt {
		flex: none;
		color: var(--ink-2);
	}
	dd {
		min-width: 0;
		overflow-wrap: anywhere;
		text-align: end;
	}
</style>
