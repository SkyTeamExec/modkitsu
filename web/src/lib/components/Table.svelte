<script lang="ts" generics="T extends { id: string }">
	import type { Snippet } from 'svelte';
	let {
		caption,
		columns,
		items,
		row,
		sorted,
		onsort
	}: {
		caption: string;
		columns: string[];
		items: T[];
		row: Snippet<[T]>;
		/** With `onsort`, the headings sort. */
		sorted?: { by: string; down: boolean };
		onsort?: (column: string) => void;
	} = $props();
</script>

<!-- Focusable, so that a wide table can be scrolled with the keyboard. `row` renders the cells. Where
     they have a `data-label`, a phone shows every row as a block of its own. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div role="region" aria-label={caption} tabindex="0">
	<table>
		<caption class="visually-hidden">{caption}</caption>
		<thead>
			<tr>
				{#each columns as column (column)}
					{let on = $derived(sorted?.by === column)}
					<th scope="col" aria-sort={on ? (sorted?.down ? 'descending' : 'ascending') : undefined}>
						{#if onsort}
							<button type="button" class="quiet sort" onclick={() => onsort(column)}>
								{column}{#if on}<span aria-hidden="true">{sorted?.down ? ' ↓' : ' ↑'}</span>{/if}
							</button>
						{:else}{column}{/if}
					</th>
				{/each}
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
		container-type: inline-size;
		overflow-x: auto;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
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
	.sort {
		min-height: 2rem;
		padding: 0;
		color: inherit;
		font: inherit;
	}
	tbody tr {
		border-top: 1px solid var(--line);
	}
	tbody tr:hover {
		background: var(--hover);
	}
	@container (max-width: 39.99rem) {
		table:has(:global([data-label])) {
			display: block;
			& thead {
				/* Still read out. */
				position: absolute;
				clip-path: inset(50%);
			}
			& tbody {
				display: block;
			}
			& tr {
				display: grid;
				grid-template-columns: repeat(2, minmax(0, 1fr));
				gap: 0.6rem 1rem;
				padding: 0.9rem 1rem;
			}
			& tbody tr:first-child {
				border-top: 0;
			}
			& :global(td) {
				min-width: 0;
				padding: 0;
				overflow-wrap: anywhere;
			}
			/* What the row is about. */
			& :global(td:first-child) {
				grid-column: 1 / -1;
				font-weight: 500;
			}
			& :global([data-label]::before) {
				content: attr(data-label);
				display: block;
				color: var(--ink-2);
				font-size: var(--small);
			}
			/* A button says itself what it does. */
			& :global(td:empty),
			& :global([data-label]:has(> :is(button, .button, form))::before) {
				display: none;
			}
		}
	}
</style>
