<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Cases from '#lib/components/Cases.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';

	let { data } = $props();
</script>

<Head title="Reports" />

<section class="stack">
	{#if data.reports.length}
		<div>
			<h2>Reports</h2>
			<p class="muted">What people say is wrong with a project. Check it, then dismiss the report or act.</p>
		</div>
		<Cases items={data.reports}>
			{#snippet about(report)}<p class="reason">{report.reason}</p>{/snippet}
			{#snippet state(report)}
				{#if report.open}<Badge tone="warn">Open</Badge>{:else}<Badge>Decided</Badge>{/if}
			{/snippet}
		</Cases>
	{:else}
		<EmptyState title="No reports"><p>What people report about a project appears here.</p></EmptyState>
	{/if}
	<Pages next={data.next} />
</section>

<style>
	.reason {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
	}
</style>
