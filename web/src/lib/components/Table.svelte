<script lang="ts" generics="T extends { id: string }">
	import type { Snippet } from 'svelte';
	let {
		caption,
		columns,
		items,
		row
	}: { caption: string; columns: string[]; items: T[]; row: Snippet<[T]> } = $props();
</script>

<!-- Focusable, so that a wide table can be scrolled with the keyboard. `row` renders the cells. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div role="region" aria-label={caption} tabindex="0">
	<table>
		<caption class="visually-hidden">{caption}</caption>
		<thead>
			<tr>
				{#each columns as column (column)}<th scope="col">{column}</th>{/each}
			</tr>
		</thead>
		<tbody>
			{#each items as item (item.id)}<tr>{@render row(item)}</tr>{/each}
		</tbody>
	</table>
</div>

<style>
	div {
		/* Hidden labels in the cells must scroll along, not widen the page. */
		position: relative;
		overflow-x: auto;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--surface);
	}
	table {
		width: 100%;
		border-collapse: collapse;
	}
	div :global(:is(th, td)) {
		padding: 0.55rem 0.9rem;
		text-align: start;
		vertical-align: middle;
	}
	div :global(time) {
		white-space: nowrap;
	}
	th {
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 500;
		white-space: nowrap;
	}
	tbody tr {
		border-top: 1px solid var(--line);
	}
	tbody tr:hover {
		background: var(--hover);
	}
</style>
