<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Month from '#lib/components/Month.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatMoney } from '#lib/content.ts';
	import { submit, takes } from '#lib/form.ts';

	let { data, form } = $props();
	let rate = $derived(form && 'rate' in form ? form.rate : undefined);
	let settle = $derived(form && 'settle' in form ? form.settle : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	// Without scripts the address opens them, and a refused form.
	let settling = $derived(data.asked === 'settle' || !!settle);
	let setting = $derived(data.asked === 'rate' || !!rate);
	const monthName = (month: 'long' | 'short') =>
		new Intl.DateTimeFormat('en-GB', { month, year: 'numeric', timeZone: 'UTC' });
	const [long, short] = [monthName('long'), monthName('short')];
	const named = (period: string, format = long) => format.format(new Date(`${period}-01T00:00:00Z`));
	const percent = (bps: number) => `${bps / 100}%`;
	let coming = $derived(data.rates.filter((r) => r.period >= data.coming));
</script>

<Head title="Share rates and settlements" />

<div class="stack">
	<header>
		<div>
			<h1>Share rates and settlements</h1>
			<p>Once a month, share what the ads brought between the creators and ModKitsu.</p>
		</div>
		<a class="button primary" href="?do=settle" onclick={(e) => takes(e) && (settling = true)}>
			<Icon name="check" />Settle a month
		</a>
	</header>

	{#if data.waits}
		<Notice><p>{named(data.over)} is over and not settled yet.</p></Notice>
	{/if}
	<Problem {problem} />

	<div class="split">
		<div class="stack">
			<h2>Settlements</h2>
			{#if data.settlements.length}
				<Parts items={data.settlements} name="settlements" size={12} label="Pages of settlements">
					{#snippet children(shown)}
						<Table
							caption="Settlements"
							columns={['Month', 'Net revenue', 'Creators get', 'ModKitsu keeps', 'State']}
							items={shown}
						>
							{#snippet row(s)}
								<td class="month">{named(s.period, short)}</td>
								<td data-label="Net revenue">{formatMoney(s.net_micros)}</td>
								<td data-label="Creators get">
									{formatMoney(s.share)} <span class="muted">{percent(s.creator_bps)}</span>
								</td>
								<td data-label="ModKitsu keeps">{formatMoney(s.net_micros - s.share)}</td>
								<td data-label="State">
									{#if s.reversal_id}
										<Badge tone="warn">Reversed</Badge>
									{:else}
										<form method="POST" action="?/reverse" {@attach enhance(submit('Settlement reversed'))}>
											<input type="hidden" name="id" value={s.transaction_id} />
											<button
												class="danger"
												data-confirm="Take back every creator's part of {named(
													s.period
												)}? It stays in the history."
												data-action="Reverse {named(s.period)}"
											>
												Reverse<span class="visually-hidden"> {named(s.period)}</span>
											</button>
										</form>
									{/if}
								</td>
							{/snippet}
						</Table>
					{/snippet}
				</Parts>
			{:else}
				<EmptyState title="No month has been settled">
					<p>When a month is over, enter what the ad network paid. Every creator then gets their part.</p>
				</EmptyState>
			{/if}
		</div>

		<div class="stack">
			<section class="panel" aria-labelledby="share">
				<h2 id="share">Creators' share</h2>
				<p class="now">
					<strong>{data.rate ? percent(data.rate.creator_bps) : 'Not set'}</strong>
					{#if data.rate}<span class="muted">since {named(data.rate.period)}</span>{/if}
				</p>
				{#each coming as r (r.period)}
					<p class="next">{percent(r.creator_bps)} from {named(r.period)}</p>
				{/each}
				<a class="button" href="?do=rate" onclick={(e) => takes(e) && (setting = true)}>
					<Icon name="edit" />Change the share
				</a>
				{#if data.rates.length > 1}
					<details>
						<summary>Every rate so far<Icon name="down" /></summary>
						<Parts items={data.rates} name="rates" size={12} label="Pages of rates">
							{#snippet children(shown)}
								<dl>
									{#each shown as r (r.period)}
										<dt>{named(r.period)}</dt>
										<dd>{percent(r.creator_bps)}</dd>
									{/each}
								</dl>
							{/snippet}
						</Parts>
					</details>
				{/if}
			</section>
			<section class="panel" aria-labelledby="sum">
				<h2 id="sum">Settled so far</h2>
				<dl>
					<dt>Net revenue</dt>
					<dd>{formatMoney(data.net)}</dd>
					<dt>Shared with creators</dt>
					<dd>{formatMoney(data.creators)}</dd>
					<dt>Kept by ModKitsu</dt>
					<dd>{formatMoney(data.net - data.creators)}</dd>
					<dt>Last month</dt>
					<dd>{data.last ? named(data.last) : 'None'}</dd>
				</dl>
				<a href="/admin/payouts">Withdrawals of creators</a>
			</section>
		</div>
	</div>
</div>

<Dialog bind:open={settling} title="Settle a month">
	<form method="POST" action="?/settle" class="stack" {@attach enhance(submit('Month settled'))}>
		<Field label="Month" hint="It has to be over, with all its days counted.">
			{#snippet control(attrs)}
				<Month
					name="period"
					label="Month"
					max={data.over}
					value={settle?.values.period ?? data.over}
					{...attrs}
				/>
			{/snippet}
		</Field>
		<Field
			label="Net ad revenue in dollars"
			hint="What was received, after the network's cut, invalid traffic and refunds."
		>
			{#snippet control(attrs)}
				<input
					name="amount"
					inputmode="decimal"
					autocomplete="off"
					required
					value={settle?.values.amount}
					{...attrs}
				/>
			{/snippet}
		</Field>
		<p class="muted">Creators see their part at once. A settlement can be reversed later.</p>
		<Problem problem={settle?.problem} />
		<div class="answers">
			<a class="button" href="/admin/revenue" onclick={(e) => takes(e) && (settling = false)}>Cancel</a>
			<button class="primary">Settle month</button>
		</div>
	</form>
</Dialog>

<Dialog bind:open={setting} title="Change the creators' share">
	<form method="POST" action="?/rate" class="stack" {@attach enhance(submit('Rate set'))}>
		<Field label="From month" hint="A coming month: past revenue keeps its rate.">
			{#snippet control(attrs)}
				<Month
					name="period"
					label="From month"
					min={data.coming}
					value={rate?.values.period ?? data.coming}
					{...attrs}
				/>
			{/snippet}
		</Field>
		<Field label="Creators' share in percent">
			{#snippet control(attrs)}
				<input
					name="percent"
					inputmode="decimal"
					autocomplete="off"
					required
					value={rate?.values.percent}
					{...attrs}
				/>
			{/snippet}
		</Field>
		<Problem problem={rate?.problem} />
		<div class="answers">
			<a class="button" href="/admin/revenue" onclick={(e) => takes(e) && (setting = false)}>Cancel</a>
			<button class="primary">Set rate</button>
		</div>
	</form>
</Dialog>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	header p {
		margin-top: 0.35rem;
	}
	h2 {
		font-size: 1.1875rem;
	}
	.panel {
		display: grid;
		justify-items: start;
		gap: 0.75rem;
	}
	.now strong {
		display: block;
		font-size: 2.5rem;
		font-weight: 600;
		letter-spacing: -0.03em;
		line-height: 1.1;
	}
	.month {
		white-space: nowrap;
	}
	.next {
		font-size: var(--small);
	}
	details,
	dl {
		width: 100%;
	}
	dl {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 0.5rem 1rem;
	}
	details dl {
		margin-top: 0.75rem;
	}
	dt {
		color: var(--ink-2);
	}
	dd {
		text-align: end;
		font-variant-numeric: tabular-nums;
	}
	.stack ~ :global(dialog) {
		--dialog: 32rem;
	}
</style>
