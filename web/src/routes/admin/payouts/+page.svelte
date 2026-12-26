<script lang="ts">
	import { untrack } from 'svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, formatMoney } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';
	import { country, feeText, METHODS } from '#lib/payouts.ts';

	let { data, form } = $props();
	let decide = $derived(form && 'decide' in form ? form.decide : undefined);
	let changed = $derived(form && 'method' in form ? form.method : undefined);
	// Kept here: news that arrive must not close what somebody is changing.
	let opened = $state<Record<string, boolean>>(untrack(() => (changed ? { [changed.id]: true } : {})));
	const tones = { requested: 'warn', paid: 'ok', rejected: 'bad', cancelled: 'neutral' } as const;
	const words = { requested: 'Waits', paid: 'Sent', rejected: 'Refused', cancelled: 'Cancelled' };
</script>

<Head title="Withdrawals" />

<div class="stack narrow">
	<h1>Withdrawals</h1>
	<p class="muted">
		ModKitsu does not send money by itself. Send each amount with the provider, then record it here.
	</p>

	{#if data.open.length}
		<Parts items={data.open} name="open" size={10} label="Pages of open withdrawals">
			{#snippet children(shown)}
				{#each shown as p (p.id)}
					<article class="panel stack" aria-label="{p.who}, {formatMoney(p.amount_micros)}">
						<header class="row">
							<h2>Send {formatMoney(p.amount_micros - p.fee_micros)}</h2>
							<Badge>{METHODS[p.method].name}</Badge>
						</header>
						<dl>
							<dt>{METHODS[p.method].to}</dt>
							<dd class="row">
								<code>{p.destination}</code>
								<Copy text={p.destination ?? ''} what="address of {p.who}" label="Copy" />
							</dd>
							{#if p.country}
								<dt>Country</dt>
								<dd>{country(p.country)}</dd>
							{/if}
							<dt>For</dt>
							<dd><a href="/users/{p.who}">{p.who}</a></dd>
							<dt>Taken from the balance</dt>
							<dd>{formatMoney(p.amount_micros)}, {formatMoney(p.fee_micros)} of it the fee</dd>
							<dt>Asked</dt>
							<dd><time datetime={p.created_at}>{formatDate(p.created_at)}</time></dd>
						</dl>
						<form method="POST" action="?/decide" class="stack" {@attach enhance(submit('Recorded'))}>
							<input type="hidden" name="id" value={p.id} />
							<Field
								label="Payment reference, or why it is not sent"
								hint="{p.who} reads this."
								error={decide?.id === p.id ? at(decide.problem, 'invalid_note') : undefined}
							>
								{#snippet control(attrs)}
									<input
										name="note"
										required
										maxlength="500"
										autocomplete="off"
										value={decide?.id === p.id ? decide.note : ''}
										{...attrs}
									/>
								{/snippet}
							</Field>
							{#if decide?.id === p.id}<Problem problem={decide.problem} fields={['invalid_note']} />{/if}
							<div class="row">
								<button
									class="primary"
									name="decision"
									value="paid"
									data-confirm="Have you sent {formatMoney(
										p.amount_micros - p.fee_micros
									)} to {p.who}? This cannot be undone here."
									data-action="Yes, it is sent"
								>
									Mark as sent
								</button>
								<button
									class="danger"
									name="decision"
									value="rejected"
									data-confirm="Refuse this withdrawal? {formatMoney(
										p.amount_micros
									)} goes back to the balance of {p.who}."
									data-action="Refuse"
								>
									Refuse
								</button>
							</div>
						</form>
					</article>
				{/each}
			{/snippet}
		</Parts>
	{:else}
		<p class="panel">Nobody waits for money.</p>
	{/if}

	<h2>Payment methods</h2>
	<Notice tone="warn">
		<p>
			Switch a method on only when somebody can really send money with it, and when the
			<a href="/legal/rewards">rewards terms</a> say how payouts work. Those points are still open there.
		</p>
	</Notice>
	{#each data.methods as m (m.id)}
		{const typed = $derived(changed?.id === m.id ? changed : undefined)}
		<details class="panel" bind:open={opened[m.id]}>
			<summary>
				<strong>{METHODS[m.id].name}</strong>
				<Badge tone={m.enabled ? 'ok' : 'neutral'}>{m.enabled ? 'On' : 'Off'}</Badge>
				<span class="muted">{feeText(m, formatMoney)}, from {formatMoney(m.minimum_micros)}</span>
			</summary>
			<form method="POST" action="?/method" class="stack" {@attach enhance(submit('Method saved'))}>
				<input type="hidden" name="id" value={m.id} />
				<label class="row">
					<input type="checkbox" name="enabled" checked={typed ? typed.values.enabled === 'on' : m.enabled} />
					Creators can choose it
				</label>
				<div class="three">
					<Field label="Fee in percent">
						{#snippet control(attrs)}
							<input
								name="percent"
								inputmode="decimal"
								required
								value={typed?.values.percent ?? m.fee_bps / 100}
								{...attrs}
							/>
						{/snippet}
					</Field>
					<Field label="Lowest fee in dollars">
						{#snippet control(attrs)}
							<input
								name="lowest"
								inputmode="decimal"
								required
								value={typed?.values.lowest ?? m.min_fee_micros / 1e6}
								{...attrs}
							/>
						{/snippet}
					</Field>
					<Field label="Least to withdraw">
						{#snippet control(attrs)}
							<input
								name="minimum"
								inputmode="decimal"
								required
								value={typed?.values.minimum ?? m.minimum_micros / 1e6}
								{...attrs}
							/>
						{/snippet}
					</Field>
				</div>
				<Problem problem={typed?.problem} />
				<div><button class="primary">Save {METHODS[m.id].name}</button></div>
			</form>
		</details>
	{/each}

	{#if data.past.length}
		<h2>Decided</h2>
		<Parts items={data.past} name="past" size={12} label="Pages of decided withdrawals">
			{#snippet children(shown)}
				<Table
					caption="Decided withdrawals"
					columns={['For', 'Method', 'Sent', 'State', 'Note']}
					items={shown}
				>
					{#snippet row(p)}
						<td>{p.who}</td>
						<td>{METHODS[p.method].name}</td>
						<td>{p.status === 'paid' ? formatMoney(p.amount_micros - p.fee_micros) : '-'}</td>
						<td><Badge tone={tones[p.status]}>{words[p.status]}</Badge></td>
						<td>{p.note || '-'}</td>
					{/snippet}
				</Table>
			{/snippet}
		</Parts>
	{/if}
</div>

<style>
	h2 {
		margin-top: 0.5rem;
	}
	article h2 {
		margin: 0;
	}
	header {
		justify-content: space-between;
	}
	dl {
		display: grid;
		grid-template-columns: minmax(8rem, auto) 1fr;
		align-items: center;
		gap: 0.4rem 1.25rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	dd {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	@container (width < 30rem) {
		dl {
			grid-template-columns: 1fr;
			gap: 0;
		}
		dd {
			margin-bottom: 0.5rem;
		}
	}
	summary {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.75rem;
		cursor: pointer;
	}
	summary strong {
		font-weight: 500;
	}
	summary .muted {
		font-size: var(--small);
	}
	details form {
		margin-top: 1rem;
	}
	label {
		justify-content: flex-start;
	}
	.three {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
		gap: 0.75rem;
	}
</style>
