<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
</script>

<Head title="Reports" />

<section class="stack">
	<h2>Reports</h2>
	{#if data.reports.length}
		<Table caption="Reports" columns={['Project', 'Reason', 'From', 'Sent', 'Status']} items={data.reports}>
			{#snippet row(report)}
				<td><a href="/moderation/items/{report.item_id}">{report.project}</a></td>
				<td><p class="reason">{report.reason}</p></td>
				<td>{report.by}</td>
				<td><time datetime={report.created_at}>{formatDate(report.created_at)}</time></td>
				<td>
					{#if report.status === 'open'}<Badge tone="warn">Open</Badge>{:else}<Badge>Decided</Badge>{/if}
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="No reports"><p>What people report appears here and in the queue.</p></EmptyState>
	{/if}
	<Pages next={data.next} />
</section>

<style>
	.reason {
		display: -webkit-box;
		overflow: hidden;
		min-width: 14rem;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow-wrap: anywhere;
	}
</style>
