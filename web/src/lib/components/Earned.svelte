<script lang="ts">
	import { formatMoney } from '#lib/content.ts';
	// What each month brought, as `monthly` gives it. The transactions say the same in words.
	let { months }: { months: [month: string, micros: number][] } = $props();
	const monthName = new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric', timeZone: 'UTC' });
	const named = (period: string) => monthName.format(new Date(`${period}-01T00:00:00Z`));
	let most = $derived(Math.max(1, ...months.map(([, sum]) => sum)));
</script>

<figure class="panel">
	<figcaption>
		<h2>Earned by month</h2>
		<span class="muted">Most in a month: {formatMoney(most > 1 ? most : 0)}</span>
	</figcaption>
	<div class="bars" aria-hidden="true">
		{#each months as [period, sum] (period)}
			<div data-tip="{named(period)}: {formatMoney(sum)}">
				<i style:height="{(Math.max(0, sum) / most) * 100}%"></i>
			</div>
		{/each}
	</div>
	<p aria-hidden="true">
		<span>{named(months[0]![0])}</span><span>{named(months.at(-1)![0])}</span>
	</p>
</figure>

<style>
	figure {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}
	figcaption {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: 0.25rem 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.muted,
	p {
		font-size: var(--small);
	}
	/* As tall as what stands beside it. */
	.bars {
		display: grid;
		flex: 1;
		grid-auto-columns: minmax(0, 1fr);
		grid-auto-flow: column;
		min-height: 11rem;
		border-bottom: 1px solid var(--line-strong);
	}
	/* The whole column answers the pointer, not only the bar. */
	.bars div {
		display: flex;
		align-items: end;
		justify-content: center;
		padding-inline: 1px;
	}
	.bars div:hover {
		background: var(--hover);
	}
	i {
		width: 100%;
		max-width: 1.5rem;
		border-radius: 4px 4px 0 0;
		background: var(--ok);
	}
	p {
		display: flex;
		justify-content: space-between;
		color: var(--ink-2);
	}
	@media (forced-colors: active) {
		i {
			background: CanvasText;
			forced-color-adjust: none;
		}
	}
</style>
