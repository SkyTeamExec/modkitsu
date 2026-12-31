<script lang="ts" generics="T">
	import type { Snippet } from 'svelte';
	import Dialog from './Dialog.svelte';
	// A few of a long list on the page, and all of them, to search in, in a dialog: the page stays as
	// short with three hundred as with ten.
	type Props = {
		title: string;
		/** What they are called: "mods". */
		what: string;
		items: T[];
		/** What is found by typing, and what tells one from another. */
		name: (item: T) => string;
		few: number;
		row: Snippet<[T]>;
		/** The least width of a column. */
		wide?: string;
		/** Parts of the list to choose from; the first is all of it. */
		parts?: { label: string; has: (item: T) => boolean }[];
	};
	let { title, what, items, name, few, row, wide = '10rem', parts = [] }: Props = $props();
	let open = $state(false);
	let typed = $state('');
	let part = $state(0);
	let shown = $derived(
		items.filter(
			(i) =>
				name(i).toLowerCase().includes(typed.trim().toLowerCase()) && (!part || (parts[part]?.has(i) ?? true))
		)
	);
</script>

{#snippet list(of: T[])}
	<ul style:--wide={wide}>
		{#each of as item (name(item))}<li>{@render row(item)}</li>{/each}
	</ul>
{/snippet}

{@render list(items.slice(0, few))}
{#if items.length > few}
	<button
		class="all needs-js"
		onclick={() => {
			[typed, part, open] = ['', 0, true];
		}}
	>
		See all {items.length}
		{what}
	</button>
	<div class="dialog">
		<Dialog bind:open {title}>
			{#if open}
				<div class="find">
					<input type="search" bind:value={typed} placeholder="Search {what}" aria-label="Search {what}" />
					{#if parts.length > 1}
						<div class="parts" role="group" aria-label="Show">
							{#each parts as p, i (p.label)}
								<button aria-pressed={part === i} onclick={() => (part = i)}>
									{p.label} <span>{items.filter(p.has).length}</span>
								</button>
							{/each}
						</div>
					{/if}
				</div>
				<!-- It keeps its height, so that nothing jumps while somebody types. -->
				<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
				<div class="scroll" role="region" aria-label={title} tabindex="0">
					{#if shown.length}{@render list(shown)}{:else}
						<p class="muted" role="status">None of the {what} is called that.</p>
					{/if}
				</div>
			{/if}
		</Dialog>
	</div>
{/if}

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, var(--wide)), 1fr));
		gap: 0.75rem 1.25rem;
		padding: 0;
		list-style: none;
	}
	li {
		min-width: 0;
	}
	.all {
		justify-self: start;
	}
	/* No box of its own, or it would leave a gap in the panel. */
	.dialog {
		--dialog: 48rem;
		display: contents;
	}
	.find {
		display: grid;
		gap: 0.75rem;
		margin-bottom: 1rem;
	}
	.parts {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.parts button {
		border-radius: 99rem;
	}
	.parts button[aria-pressed='true'] {
		border-color: transparent;
		background: var(--chosen);
		color: var(--on-chosen);
	}
	.parts span {
		font-variant-numeric: tabular-nums;
		font-weight: 400;
	}
	.scroll {
		height: min(26rem, 55dvh);
		overflow: auto;
		overscroll-behavior: contain;
		padding: 0.25rem;
	}
</style>
