<script lang="ts">
	import { page } from '$app/state';
	import Head from '#lib/components/Head.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Transactions from '#lib/components/Transactions.svelte';
	import { formatMoney } from '#lib/content.ts';

	let { data, form } = $props();
	const monthName = new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' });
	const named = (period: string) => monthName.format(new Date(`${period}-01T00:00:00Z`));

	/** What each month brought, oldest first. A month that goes on over the edge of this page is left out. */
	let months = $derived.by(() => {
		const sums: Record<string, number> = {};
		for (const { period, amount_micros } of data.items)
			if (period) sums[period] = (sums[period] ?? 0) + amount_micros;
		const all = Object.entries(sums).sort(([a], [b]) => a.localeCompare(b));
		return all.slice(data.next ? 1 : 0, page.url.searchParams.has('cursor') ? -1 : undefined);
	});
	let most = $derived(Math.max(1, ...months.map(([, sum]) => sum)));
</script>

<Head title="Transactions" />

<div class="stack narrow">
	<nav aria-label="Breadcrumb"><a href="/revenue">Revenue</a></nav>
	<h1 id="transactions">Transactions</h1>
	{#if months.length > 1}
		<figure class="panel">
			<figcaption>Earned by month</figcaption>
			<!-- The list below says the same in words. -->
			<div class="bars" aria-hidden="true">
				{#each months as [period, sum] (period)}
					<div data-tip="{named(period)}: {formatMoney(sum)}">
						<svg viewBox="0 0 10 100" preserveAspectRatio="none">
							<rect
								width="10"
								height={(Math.max(0, sum) / most) * 100}
								y={100 - (Math.max(0, sum) / most) * 100}
							/>
						</svg>
					</div>
				{/each}
			</div>
			<p class="ends" aria-hidden="true">
				<span>{named(months[0]![0])}</span><span>{named(months.at(-1)![0])}</span>
			</p>
		</figure>
	{/if}
	<Problem problem={form?.problem} />
	{#if data.items.length}
		<Transactions items={data.items} labelledby="transactions" />
		<Pages next={data.next} />
	{:else}
		<p class="muted">Nothing has been booked yet.</p>
	{/if}
</div>

<style>
	figure {
		color: var(--ink-2);
		font-size: var(--small);
	}
	.bars {
		display: grid;
		grid-auto-columns: minmax(0, 1fr);
		grid-auto-flow: column;
		height: 9rem;
		margin-top: 0.5rem;
		border-bottom: 1px solid var(--line-strong);
	}
	/* The whole column answers the pointer, not only the bar. */
	.bars div {
		display: grid;
		justify-items: center;
		min-height: 0;
		padding-inline: 1px;
	}
	.bars div:hover {
		background: var(--hover);
	}
	svg {
		width: 100%;
		max-width: 1.5rem;
		height: 100%;
		min-height: 0;
	}
	rect {
		fill: var(--ok);
	}
	.ends {
		display: flex;
		justify-content: space-between;
		padding-top: 0.35rem;
	}
	@media (forced-colors: active) {
		rect {
			fill: CanvasText;
		}
	}
</style>
