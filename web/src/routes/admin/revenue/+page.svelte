<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Month from '#lib/components/Month.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Field from '#lib/components/Field.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatMoney } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let rate = $derived(form && 'rate' in form ? form.rate : undefined);
	let settle = $derived(form && 'settle' in form ? form.settle : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
</script>

<Head title="Share rates and settlements" />

<div class="stack narrow">
	<h1>Share rates and settlements</h1>

	<h2>Creators' share</h2>
	<Parts items={data.rates} name="rates" size={12} label="Pages of rates">
		{#snippet children(shown)}
			<Table caption="Creators' share by starting month" columns={['From', 'Share']} items={shown}>
				{#snippet row(r)}
					<td>{r.period}</td>
					<td>{r.creator_bps / 100}%</td>
				{/snippet}
			</Table>
		{/snippet}
	</Parts>
	<form method="POST" action="?/rate" class="stack panel" {@attach enhance(submit('Rate set'))}>
		<Field label="From month" hint="A coming month: past revenue keeps its rate.">
			{#snippet control(attrs)}
				<Month name="period" label="From month" min={data.coming} value={rate?.values.period} {...attrs} />
			{/snippet}
		</Field>
		<Field label="Creators' share in percent">
			{#snippet control(attrs)}
				<input name="percent" inputmode="decimal" required value={rate?.values.percent} {...attrs} />
			{/snippet}
		</Field>
		<Problem problem={rate?.problem} />
		<div><button class="primary">Set rate</button></div>
	</form>

	<h2>Settle a month</h2>
	<form method="POST" action="?/settle" class="stack panel" {@attach enhance(submit('Month settled'))}>
		<Field label="Month" hint="It has to be over, with all its days counted.">
			{#snippet control(attrs)}
				<Month name="period" label="Month" max={data.over} value={settle?.values.period} {...attrs} />
			{/snippet}
		</Field>
		<Field
			label="Net ad revenue in dollars"
			hint="What was received, after the network's cut, invalid traffic and refunds."
		>
			{#snippet control(attrs)}
				<input name="amount" inputmode="decimal" required value={settle?.values.amount} {...attrs} />
			{/snippet}
		</Field>
		<Problem problem={settle?.problem} />
		<div><button class="primary">Settle month</button></div>
	</form>

	<h2>Settlements</h2>
	<Problem {problem} />
	{#if data.settlements.length}
		<Parts items={data.settlements} name="settlements" size={12} label="Pages of settlements">
			{#snippet children(shown)}
				<Table caption="Settlements" columns={['Month', 'Net revenue', 'Share', 'State']} items={shown}>
					{#snippet row(s)}
						<td>{s.period}</td>
						<td>{formatMoney(s.net_micros)}</td>
						<td>{s.creator_bps / 100}%</td>
						<td>
							{#if s.reversal_id}
								<Badge tone="warn">Reversed</Badge>
							{:else}
								<form method="POST" action="?/reverse" {@attach enhance(submit('Settlement reversed'))}>
									<input type="hidden" name="id" value={s.transaction_id} />
									<button
										class="danger"
										data-confirm="Take back every creator's part of {s.period}? It stays in the history."
										data-action="Reverse {s.period}"
									>
										Reverse<span class="visually-hidden"> {s.period}</span>
									</button>
								</form>
							{/if}
						</td>
					{/snippet}
				</Table>
			{/snippet}
		</Parts>
	{:else}
		<p class="muted">No month has been settled.</p>
	{/if}
</div>

<style>
	h2 {
		margin-top: 0.75rem;
	}
</style>
