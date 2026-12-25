<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, formatMoney } from '#lib/content.ts';

	let { data } = $props();
	const kinds = { ad_revenue: 'Share of ad revenue', reversal: 'Correction', payout: 'Payout' };
</script>

<svelte:head><title>Revenue | ModKitsu</title></svelte:head>

<div class="stack narrow">
	<h1>Revenue</h1>
	<dl class="panel">
		<dt>Balance</dt>
		<dd>{formatMoney(data.balance)}</dd>
	</dl>
	{#if !data.payouts}<p>Payouts are not available yet. No ads run on ModKitsu at the moment.</p>{/if}
	<p class="muted">
		Creators share the net ad revenue of a month by the valid page views of their projects, and each project's
		part by the shares its team has set.
	</p>
	{#if data.items.length}
		<h2>History</h2>
		<Table caption="Revenue history" columns={['Booked', 'Month', 'What', 'Amount']} items={data.items}>
			{#snippet row(e)}
				<td><time datetime={e.created_at}>{formatDate(e.created_at)}</time></td>
				<td>{e.period}</td>
				<td>{kinds[e.kind]}</td>
				<td>{formatMoney(e.amount_micros)}</td>
			{/snippet}
		</Table>
		<Pages next={data.next} first="Newest" more="Older" />
	{:else}
		<EmptyState title="Nothing earned yet">
			<p>When the revenue of a month is divided and your projects were viewed, your part appears here.</p>
		</EmptyState>
	{/if}
</div>

<style>
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	dd {
		font-size: 1.75rem;
		font-weight: 600;
		overflow-wrap: anywhere;
	}
</style>
