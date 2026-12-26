<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
	const day = (iso: string) => Date.parse(iso) / 86_400_000;
	// Newest first in the data; a day that was not counted leaves its place empty.
	let first = $derived(day(data.days.at(-1)?.day ?? ''));
	const most = (what: 'downloads' | 'views') => Math.max(1, ...data.days.map((d) => d[what]));
	let top = $derived({ downloads: most('downloads'), views: most('views') });
	const number = new Intl.NumberFormat('en-US');
</script>

<Head title="Statistics of {data.project.title}" />

{#snippet chart(what: 'downloads' | 'views', title: string, tone: string)}
	<section class="panel {tone}">
		<h3>{title}</h3>
		<p class="total">{number.format(data.totals[what])}</p>
		<p class="muted">in the last {data.days.length} counted days</p>
		<!-- The table below says the same in text. -->
		<div class="plot" aria-hidden="true">
			<span class="top">{number.format(top[what])}</span>
			<div class="days">
				{#each data.days as d (d.id)}
					<div
						style:grid-column={day(d.day) - first + 1}
						data-tip="{formatDate(d.day)}: {number.format(d[what])}"
					>
						<i style:height="{(d[what] / top[what]) * 100}%"></i>
					</div>
				{/each}
			</div>
			<p>
				<span>{formatDate(data.days.at(-1)!.day)}</span>
				{#if data.days.length > 1}<span>{formatDate(data.days[0]!.day)}</span>{/if}
			</p>
		</div>
	</section>
{/snippet}

<section class="stack">
	<h2 class="visually-hidden">Statistics</h2>
	{#if data.days.length}
		<div class="charts">
			{@render chart('downloads', 'Downloads', 'accent')}
			{@render chart('views', 'Page views', 'calm')}
		</div>
		<Parts items={data.days} name="days" size={10} label="Pages of days">
			{#snippet children(shown)}
				<Table
					caption="Downloads and page views by day"
					columns={['Day', 'Downloads', 'Page views']}
					items={shown}
				>
					{#snippet row(d)}
						<td><time datetime={d.day}>{formatDate(d.day)}</time></td>
						<td>{number.format(d.downloads)}</td>
						<td>{number.format(d.views)}</td>
					{/snippet}
				</Table>
			{/snippet}
		</Parts>
	{:else}
		<EmptyState title="Nothing counted yet">
			<p>Downloads and page views show here once their first day has ended.</p>
		</EmptyState>
	{/if}
	<p class="panel muted">
		Days are counted in UTC and appear some hours after they end. A visitor counts once a day for each version
		downloaded and once a day for the page. Bots and your own team's page views are left out.
	</p>
</section>

<style>
	.charts {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(22rem, 100%), 1fr));
		gap: 1.5rem;
	}
	h3 {
		font-size: 1rem;
		font-weight: 600;
	}
	.total {
		font-size: 2.25rem;
		font-weight: 600;
		line-height: 1.2;
	}
	.plot {
		margin-top: 1.25rem;
		color: var(--ink-2);
		font-size: var(--small);
	}
	.top {
		display: block;
		border-bottom: 1px solid var(--line);
	}
	.days {
		display: grid;
		grid-auto-columns: minmax(0, 1fr);
		grid-auto-flow: column;
		height: 9rem;
		border-bottom: 1px solid var(--line-strong);
	}
	/* The whole column answers the pointer, not only the bar. */
	.days div {
		display: flex;
		grid-row: 1;
		align-items: end;
		justify-content: center;
		padding-inline: 1px;
	}
	.days div:hover {
		background: var(--hover);
	}
	i {
		width: 100%;
		max-width: 1.5rem;
		border-radius: 4px 4px 0 0;
		background: var(--bar);
	}
	.accent {
		--bar: var(--accent);
	}
	.calm {
		--bar: var(--ink-2);
	}
	.plot p {
		display: flex;
		justify-content: space-between;
		padding-top: 0.35rem;
	}
	@media (forced-colors: active) {
		i {
			background: CanvasText;
			forced-color-adjust: none;
		}
	}
</style>
