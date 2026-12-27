<script lang="ts">
	import { onMount } from 'svelte';
	import { enhance } from '$app/forms';
	import { formatMoney, parseDecimal } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';
	import { COUNTRIES, fee, feeText, METHODS, type Method } from '#lib/payouts.ts';
	import Field from './Field.svelte';
	import Icon from './Icon.svelte';
	import Problem from './Problem.svelte';
	import Select from './Select.svelte';
	type Values = Record<'method' | 'amount' | 'destination' | 'country', string>;
	type Props = {
		methods: Method[];
		available: number;
		/** The ID of this request. */
		request: string;
		form?: { values: Values; problem: { code: string; detail: string } };
		oncancel?: () => void;
	};
	let { methods, available, request, form, oncancel }: Props = $props();
	// First how, then how much and where. Before script runs, both are there.
	let step = $state(0);
	onMount(() => void (step = 1));
	let chosen = $derived(form?.values.method ?? methods[0]!.id);
	let method = $derived(methods.find((m) => m.id === chosen) ?? methods[0]!);
	let amount = $derived(form?.values.amount ?? '');
	let micros = $derived(parseDecimal(amount.trim().replace(/^\$/, ''), 6) ?? 0);
	let cost = $derived(fee(method, micros));
	let asks = $derived(step ? METHODS[method.id] : { to: 'Where to send it', hint: 'An address or a name.' });
	const fields = ['invalid_amount', 'below_minimum', 'not_enough', 'invalid_destination', 'invalid_country'];
	let details: HTMLElement;
	function next(e: Event) {
		if (step !== 1) return;
		e.preventDefault();
		step = 2;
		// Shown only after this event.
		setTimeout(() => details.querySelector('input')?.focus());
	}
</script>

<form
	method="POST"
	action="/revenue?/withdraw"
	class="stack"
	onsubmitcapture={(e) => {
		// Enter in the first step goes on, it does not send.
		if (step === 1) {
			e.stopImmediatePropagation();
			next(e);
		}
	}}
	{@attach enhance(submit('Withdrawal requested'))}
>
	<input type="hidden" name="id" value={request} />
	{#if step}
		<ol>
			<li aria-current={step === 1 ? 'step' : undefined}>Method</li>
			<li aria-current={step === 2 ? 'step' : undefined}>Details</li>
		</ol>
	{/if}

	<fieldset hidden={step === 2}>
		<legend>How do you want it?</legend>
		{#each methods as m (m.id)}
			<label>
				<input
					type="radio"
					name="method"
					value={m.id}
					checked={m.id === chosen}
					onchange={() => (chosen = m.id)}
				/>
				<span>
					<strong>{METHODS[m.id].name}</strong>
					<small>{METHODS[m.id].about}</small>
				</span>
				<small>
					{feeText(m, formatMoney)}<br />from {formatMoney(m.minimum_micros)}
				</small>
			</label>
		{/each}
	</fieldset>

	<div class="stack" hidden={step === 1} bind:this={details}>
		<Field
			label="Amount in dollars"
			hint="You have {formatMoney(available)} available. The least is {formatMoney(method.minimum_micros)}."
			error={at(form?.problem, 'invalid_amount', 'below_minimum', 'not_enough')}
		>
			{#snippet control(attrs)}
				<span class="amount">
					<input
						name="amount"
						inputmode="decimal"
						autocomplete="off"
						required={step !== 1}
						bind:value={amount}
						{...attrs}
					/>
					{#if step}
						<button type="button" onclick={() => (amount = String(Math.floor(available / 1e4) / 100))}>
							All of it
						</button>
					{/if}
				</span>
			{/snippet}
		</Field>
		{#if !step || method.id === 'gift_card'}
			<Field label="Country" error={at(form?.problem, 'invalid_country')}>
				{#snippet control(attrs)}
					<Select
						name="country"
						label="Country"
						value={form?.values.country}
						options={[{ value: '', label: 'Choose' }, ...COUNTRIES]}
						{...attrs}
					/>
				{/snippet}
			</Field>
		{/if}
		<Field label={asks.to} hint={asks.hint} error={at(form?.problem, 'invalid_destination')}>
			{#snippet control(attrs)}
				<input
					name="destination"
					autocomplete="off"
					maxlength="254"
					required={step !== 1}
					value={form?.values.destination}
					{...attrs}
				/>
			{/snippet}
		</Field>
		{#if step}
			<div role="status">
				<dl>
					<dt>Fee</dt>
					<dd>{micros ? formatMoney(cost) : '-'}</dd>
					<dt>You receive</dt>
					<dd><strong>{micros > cost ? formatMoney(micros - cost) : '-'}</strong></dd>
				</dl>
			</div>
		{/if}
		<p class="muted">
			A person sends it. Until then you can cancel it, and we delete the address as soon as it is done.
		</p>
	</div>

	<Problem problem={form?.problem} {fields} />
	<div class="row">
		{#if step === 2}
			<button type="button" onclick={() => (step = 1)}><Icon name="left" />Back</button>
		{:else if oncancel}
			<button type="button" onclick={oncancel}>Cancel</button>
		{/if}
		{#if step === 1}
			<button type="button" class="primary" onclick={next}>Next<Icon name="right" /></button>
		{:else}
			<button class="primary">Withdraw</button>
		{/if}
	</div>
</form>

<style>
	[hidden] {
		display: none;
	}
	ol {
		display: flex;
		gap: 1.5rem;
		padding: 0;
		color: var(--ink-2);
		list-style: none;
	}
	li {
		padding-bottom: 0.2rem;
		border-bottom: 2px solid transparent;
	}
	[aria-current] {
		border-color: var(--accent);
		color: var(--ink);
		font-weight: 500;
	}
	fieldset {
		display: grid;
		gap: 0.5rem;
		min-width: 0;
		padding: 0;
		border: 0;
	}
	legend {
		margin-bottom: 0.5rem;
		font-weight: 500;
	}
	label {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.75rem 1rem;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		cursor: pointer;
	}
	label:hover {
		background: var(--hover);
	}
	label:has(:checked) {
		border-color: var(--link);
		box-shadow: inset 0 0 0 1px var(--link);
	}
	label span {
		display: grid;
		flex: 1;
		min-width: 0;
	}
	label strong {
		font-weight: 500;
	}
	small {
		color: var(--ink-2);
		font-size: var(--small);
	}
	label > small {
		text-align: end;
	}
	.amount {
		display: flex;
		gap: 0.5rem;
	}
	.amount input {
		flex: 1;
		min-width: 0;
	}
	dl {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 0.3rem 1rem;
		padding: 0.75rem 1rem;
		border-radius: var(--radius);
		background: var(--ground);
		font-variant-numeric: tabular-nums;
	}
	dd {
		text-align: end;
	}
	.muted {
		font-size: var(--small);
	}
	.row {
		justify-content: flex-end;
	}
</style>
