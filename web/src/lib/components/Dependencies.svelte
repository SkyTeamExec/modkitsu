<script lang="ts" module>
	const kinds = {
		required: 'Required',
		optional: 'Optional',
		embedded: 'Included in the file',
		incompatible: 'Does not work with'
	};
</script>

<script lang="ts">
	import Parts from './Parts.svelte';
	import type { Version } from '#lib/server/api.ts';
	// `query` keeps the chosen version and loader.
	let { items, query = '' }: { items: Version['dependencies']; query?: string } = $props();
	const order = Object.keys(kinds);
	let sorted = $derived(items.toSorted((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind)));
	const groups = (shown: typeof items) =>
		Object.entries(kinds)
			.map(([kind, label]) => ({ kind, label, items: shown.filter((d) => d.kind === kind) }))
			.filter((group) => group.items.length);
</script>

<Parts items={sorted} name="dependencies" label="Pages of dependencies">
	{#snippet children(shown)}
		<dl>
			{#each groups(shown) as { kind, label, items } (kind)}
				<div>
					<dt>{label}</dt>
					{#each items as item, n (n)}
						<dd>
							{#if item.project_slug}<a class="title" href="/projects/{item.project_slug}{query}">
									{item.project_title}
								</a>
							{:else}A project that is not public{/if}
						</dd>
					{/each}
				</div>
			{/each}
		</dl>
	{/snippet}
</Parts>

<style>
	dl {
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--surface);
	}
	div {
		padding: 0.75rem 0.9rem;
	}
	div + div {
		border-top: 1px solid var(--line);
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	dd {
		padding: 0.15rem 0;
		overflow-wrap: anywhere;
	}
</style>
