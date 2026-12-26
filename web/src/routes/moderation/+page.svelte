<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Table from '#lib/components/Table.svelte';

	let { data } = $props();
</script>

<Head title="Review queue" />

<section class="stack">
	<h2>Waiting for a decision</h2>
	{#if data.items.length}
		<p class="muted">Oldest first.</p>
		<Table caption="Review queue" columns={['Project', 'Kind', 'From', 'Files', 'Scan']} items={data.items}>
			{#snippet row(item)}
				<td><a href="/moderation/items/{item.id}">{item.project}</a></td>
				<td>
					{#if item.kind === 'report'}<Badge tone="warn">Report</Badge>{:else}<Badge>Version</Badge>{/if}
				</td>
				<td>
					<div class="row">
						{item.by}{#if item.new_creator}
							<Badge>New creator</Badge>{/if}
					</div>
				</td>
				<td class="files">{item.files.join(', ')}</td>
				<td>
					{#if item.findings}<Badge tone="bad">
							{item.findings}
							{item.findings === 1 ? 'finding' : 'findings'}
						</Badge>
					{:else if item.kind === 'version'}No known threats found{/if}
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="Nothing is waiting"><p>New versions and reports appear here.</p></EmptyState>
	{/if}
	<Pages next={data.next} />
</section>

<style>
	.files {
		min-width: 10rem;
		overflow-wrap: anywhere;
	}
</style>
