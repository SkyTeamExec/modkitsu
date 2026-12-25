<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
	const number = new Intl.NumberFormat('en-US');
</script>

<svelte:head><title>Statistics of {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack narrow">
	<h2>Statistics</h2>
	<p class="muted">
		Days are counted in UTC and appear some hours after they end. A visitor counts once a day for each version
		downloaded and once a day for the page. Bots and your own team's page views are left out.
	</p>
	{#if data.days.length}
		<dl class="panel">
			<div>
				<dt>Downloads, last {data.days.length} counted days</dt>
				<dd>{number.format(data.totals.downloads)}</dd>
			</div>
			<div>
				<dt>Page views, same days</dt>
				<dd>{number.format(data.totals.views)}</dd>
			</div>
		</dl>
		<Table
			caption="Downloads and page views by day"
			columns={['Day', 'Downloads', 'Page views']}
			items={data.days}
		>
			{#snippet row(d)}
				<td><time datetime={d.day}>{formatDate(d.day)}</time></td>
				<td>{number.format(d.downloads)}</td>
				<td>{number.format(d.views)}</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="Nothing counted yet">
			<p>Downloads and page views show here once their first day has ended.</p>
		</EmptyState>
	{/if}
</section>

<style>
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
		gap: 0.75rem 1.5rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	dd {
		font-size: 1.75rem;
		font-weight: 600;
	}
</style>
