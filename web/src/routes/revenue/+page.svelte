<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import { formatDate, formatMoney } from '#lib/content.ts';

	let { data } = $props();
	const kinds = { ad_revenue: 'Share of ad revenue', reversal: 'Correction', payout: 'Payout' };
	const monthName = new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' });
	const named = (period: string) => monthName.format(new Date(`${period}-01T00:00:00Z`));

	/** What each month brought, oldest first. A month that goes on over the edge of this page is left out. */
	let months = $derived.by(() => {
		const sums: Record<string, number> = {};
		for (const { period, kind, amount_micros } of data.items)
			if (kind !== 'payout') sums[period] = (sums[period] ?? 0) + amount_micros;
		const all = Object.entries(sums).sort(([a], [b]) => a.localeCompare(b));
		return all.slice(data.next ? 1 : 0, page.url.searchParams.has('cursor') ? -1 : undefined);
	});
	let most = $derived(Math.max(1, ...months.map(([, sum]) => sum)));
</script>

<Head title="Revenue" />

<div class="stack">
	<h1>Revenue</h1>
	<div class="split">
		<div class="stack">
			<section class="panel">
				<dl>
					<dt>Balance</dt>
					<dd>{formatMoney(data.balance)}</dd>
				</dl>
				{#if months.length > 1}
					<figure>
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
			</section>
			{#if data.items.length}
				<h2 id="history">History</h2>
				<ul class="panel" aria-labelledby="history">
					{#each data.items as e (e.id)}
						<li>
							<div>
								<strong>{named(e.period)}</strong>
								<p class="muted">
									{kinds[e.kind]}, booked <time datetime={e.created_at}>{formatDate(e.created_at)}</time>
								</p>
							</div>
							<span>{formatMoney(e.amount_micros)}</span>
						</li>
					{/each}
				</ul>
				<Pages next={data.next} />
			{:else}
				<EmptyState title="Nothing earned yet">
					<p>When the revenue of a month is divided and your projects were viewed, your part appears here.</p>
				</EmptyState>
			{/if}
		</div>
		<aside class="stack" aria-label="About revenue">
			{#if !data.payouts}
				<section class="panel">
					<h2>Payouts</h2>
					<p>Payouts are not available yet. No ads run on ModKitsu at the moment.</p>
				</section>
			{/if}
			<section class="panel">
				<h2>How it is divided</h2>
				<p>
					Creators share the net ad revenue of a month by the valid page views of their projects, and each
					project's part by the shares its team has set.
				</p>
				<a class="button" href="/legal/rewards-info"><Icon name="help" />Rewards explained</a>
				<a class="button" href="/dashboard"><Icon name="dashboard" />Your projects</a>
			</section>
		</aside>
	</div>
</div>

<style>
	dt {
		color: var(--ink-2);
	}
	dd {
		font-size: clamp(2.25rem, 7cqw, 3.25rem);
		font-weight: 600;
		letter-spacing: -0.03em;
		line-height: 1.15;
		overflow-wrap: anywhere;
	}
	figure {
		margin-top: 1.75rem;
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
	ul {
		padding: 0.25rem 1.5rem;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.75rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li strong,
	li > span {
		font-weight: 500;
		font-variant-numeric: tabular-nums;
	}
	li > span {
		white-space: nowrap;
	}
	li p {
		font-size: var(--small);
	}
	aside section {
		display: grid;
		justify-items: start;
		gap: 0.75rem;
		padding: 1.25rem;
	}
	@media (forced-colors: active) {
		rect {
			fill: CanvasText;
		}
	}
</style>
