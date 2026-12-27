<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, formatMoney } from '#lib/content.ts';
	import { at, submit, takes } from '#lib/form.ts';
	import { country, feeText, METHODS } from '#lib/payouts.ts';

	let { data, form } = $props();
	let decide = $derived(form && 'decide' in form ? form.decide : undefined);
	let changed = $derived(form && 'method' in form ? form.method : undefined);
	// Without scripts the address opens them, and a refused form.
	let asked = $derived(
		decide
			? { what: decide.decision === 'paid' ? 'send' : 'refuse', id: decide.id }
			: changed
				? { what: 'method', id: changed.id as string }
				: data.asked
	);
	let one = $derived(data.open.find((p) => p.id === asked.id));
	let method = $derived(data.methods.find((m) => m.id === asked.id));
	let sending = $derived(asked.what === 'send' && !!one);
	let refusing = $derived(asked.what === 'refuse' && !!one);
	let editing = $derived(asked.what === 'method' && !!method);
	const net = (p: { amount_micros: number; fee_micros: number }) => p.amount_micros - p.fee_micros;
	let total = $derived(data.open.reduce((sum, p) => sum + net(p), 0));
	const tones = { requested: 'warn', paid: 'ok', rejected: 'bad', cancelled: 'neutral' } as const;
	const words = { requested: 'Waits', paid: 'Sent', rejected: 'Refused', cancelled: 'Cancelled' };
	/** What a refused form said about this one. */
	let typed = $derived(decide && decide.id === one?.id ? decide : undefined);
	let values = $derived(changed && changed.id === method?.id ? changed.values : undefined);
</script>

<Head title="Withdrawals" />

{#snippet cancel(close: () => void)}
	<a class="button" href="/admin/payouts" onclick={(e) => takes(e) && close()}>Cancel</a>
{/snippet}

<div class="stack">
	<header>
		<h1>Withdrawals</h1>
		<p>
			ModKitsu does not send money by itself. Send each amount with the provider, then mark it here as sent.
		</p>
	</header>

	<div class="split">
		<div class="stack">
			<div class="head">
				<h2>To send</h2>
				{#if data.open.length}
					<p><strong>{formatMoney(total)}</strong> in total</p>
				{/if}
			</div>
			{#if data.open.length}
				<Parts items={data.open} name="open" size={10} label="Pages of open withdrawals">
					{#snippet children(shown)}
						<ul class="queue">
							{#each shown as p (p.id)}
								<li>
									<article aria-label="{p.who}, {formatMoney(p.amount_micros)}">
										<div>
											<h3>{formatMoney(net(p))}</h3>
											<p>for <a href="/users/{p.who}">{p.who}</a></p>
										</div>
										<div class="to">
											<p>{METHODS[p.method].to}</p>
											<p class="address">
												<code>{p.destination}</code>
												<Copy text={p.destination ?? ''} what="address of {p.who}" label="Copy" />
											</p>
											<p>
												Asked on <time datetime={p.created_at}>
													{formatDate(p.created_at)}
												</time>{#if p.country}
													from {country(p.country)}{/if}
											</p>
										</div>
										<div class="answers">
											<a
												class="button"
												href="?refuse={p.id}"
												onclick={(e) =>
													takes(e) && ((asked = { what: 'refuse', id: p.id }), (refusing = true))}
											>
												Refuse<span class="visually-hidden"> {p.who}, {formatMoney(p.amount_micros)}</span>
											</a>
											<a
												class="button primary"
												href="?send={p.id}"
												onclick={(e) => takes(e) && ((asked = { what: 'send', id: p.id }), (sending = true))}
											>
												<Icon name="check" />Mark as sent
											</a>
										</div>
									</article>
								</li>
							{/each}
						</ul>
					{/snippet}
				</Parts>
			{:else}
				<EmptyState title="Nobody waits for money">
					<p>When a creator asks for a withdrawal, it is listed here with the address to send it to.</p>
				</EmptyState>
			{/if}

			{#if data.past.length}
				<h2>Done</h2>
				<Parts items={data.past} name="past" size={12} label="Pages of decided withdrawals">
					{#snippet children(shown)}
						<Table
							caption="Decided withdrawals"
							columns={['Creator', 'Sent', 'Method', 'State', 'Date', 'Note']}
							items={shown}
						>
							{#snippet row(p)}
								<td>{p.who}</td>
								<td class="sum" data-label="Sent">{p.status === 'paid' ? formatMoney(net(p)) : '-'}</td>
								<td data-label="Method">{METHODS[p.method].name}</td>
								<td data-label="State"><Badge tone={tones[p.status]}>{words[p.status]}</Badge></td>
								<td data-label="Date">
									{#if p.decided_at}
										<time datetime={p.decided_at}>{formatDate(p.decided_at)}</time>
									{:else}-{/if}
								</td>
								<td class="note" data-label="Note">{p.note || '-'}</td>
							{/snippet}
						</Table>
					{/snippet}
				</Parts>
			{/if}
		</div>

		<section class="panel" aria-labelledby="methods">
			<h2 id="methods">Payment methods</h2>
			<ul class="methods">
				{#each data.methods as m (m.id)}
					<li>
						<div>
							<p><strong>{METHODS[m.id].name}</strong></p>
							<p class="muted">{feeText(m, formatMoney)}, from {formatMoney(m.minimum_micros)}</p>
						</div>
						<Badge tone={m.enabled ? 'ok' : 'neutral'}>{m.enabled ? 'On' : 'Off'}</Badge>
						<a
							class="button"
							href="?method={m.id}"
							aria-label="Change {METHODS[m.id].name}"
							onclick={(e) => takes(e) && ((asked = { what: 'method', id: m.id }), (editing = true))}
						>
							<Icon name="edit" />
						</a>
					</li>
				{/each}
			</ul>
			<p class="muted">
				Switch a method on only when somebody can really send money with it, and when the
				<a href="/legal/rewards">rewards terms</a> say how payouts work. Those points are still open there.
			</p>
		</section>
	</div>
</div>

<Dialog bind:open={sending} title={one ? `${formatMoney(net(one))} for ${one.who}` : 'Mark as sent'}>
	{#if one}
		<form method="POST" action="?/decide" class="stack" {@attach enhance(submit('Marked as sent'))}>
			<input type="hidden" name="id" value={one.id} />
			<dl>
				<dt>{METHODS[one.method].to}</dt>
				<dd class="address">
					<code>{one.destination}</code>
					<Copy text={one.destination ?? ''} what="address" label="Copy" />
				</dd>
				<dt>Method</dt>
				<dd>{METHODS[one.method].name}</dd>
				<dt>Taken from the balance</dt>
				<dd>{formatMoney(one.amount_micros)}, {formatMoney(one.fee_micros)} of it the fee</dd>
			</dl>
			<Field
				label="Payment reference"
				hint="The number the provider gave to the payment. {one.who} reads it."
				error={at(typed?.problem, 'invalid_note')}
			>
				{#snippet control(attrs)}
					<input
						name="note"
						required
						maxlength="500"
						autocomplete="off"
						value={typed?.decision === 'paid' ? typed.note : ''}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Problem problem={typed?.problem} fields={['invalid_note']} />
			<p class="muted">Do this after you have sent the money. It cannot be undone here.</p>
			<div class="answers">
				{@render cancel(() => (sending = false))}
				<button class="primary" name="decision" value="paid">Yes, it is sent</button>
			</div>
		</form>
	{/if}
</Dialog>

<Dialog bind:open={refusing} title={one ? `Refuse the withdrawal of ${one.who}` : 'Refuse'}>
	{#if one}
		<form method="POST" action="?/decide" class="stack" {@attach enhance(submit('Withdrawal refused'))}>
			<input type="hidden" name="id" value={one.id} />
			<p>{formatMoney(one.amount_micros)} goes back to the balance of {one.who}.</p>
			<Field
				label="Reason"
				hint="{one.who} reads this. Say what to change before asking again."
				error={at(typed?.problem, 'invalid_note')}
			>
				{#snippet control(attrs)}
					<textarea name="note" rows="3" required maxlength="500" {...attrs}
						>{typed?.decision === 'rejected' ? typed.note : ''}</textarea
					>
				{/snippet}
			</Field>
			<Problem problem={typed?.problem} fields={['invalid_note']} />
			<div class="answers">
				{@render cancel(() => (refusing = false))}
				<button class="danger" name="decision" value="rejected">Refuse</button>
			</div>
		</form>
	{/if}
</Dialog>

<Dialog bind:open={editing} title={method ? METHODS[method.id].name : 'Payment method'}>
	{#if method}
		<form method="POST" action="?/method" class="stack" {@attach enhance(submit('Method saved'))}>
			<input type="hidden" name="id" value={method.id} />
			<label class="switch">
				<input type="checkbox" name="enabled" checked={values ? values.enabled === 'on' : method.enabled} />
				Creators can choose it
			</label>
			<div class="two">
				<Field label="Fee in percent">
					{#snippet control(attrs)}
						<input
							name="percent"
							inputmode="decimal"
							required
							value={values?.percent ?? method.fee_bps / 100}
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
							value={values?.lowest ?? method.min_fee_micros / 1e6}
							{...attrs}
						/>
					{/snippet}
				</Field>
			</div>
			<Field label="Least to withdraw, in dollars">
				{#snippet control(attrs)}
					<input
						name="minimum"
						inputmode="decimal"
						required
						value={values?.minimum ?? method.minimum_micros / 1e6}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Problem problem={values && changed?.problem} />
			<div class="answers">
				{@render cancel(() => (editing = false))}
				<button class="primary">Save {METHODS[method.id].name}</button>
			</div>
		</form>
	{/if}
</Dialog>

<style>
	header p {
		margin-top: 0.35rem;
	}
	h2 {
		font-size: 1.1875rem;
	}
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: 0.25rem 1rem;
	}
	ul {
		display: grid;
		padding: 0;
		list-style: none;
	}
	.queue {
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		container-type: inline-size;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	article {
		display: grid;
		gap: 1rem 1.5rem;
		padding: 1.25rem 1.5rem;
	}
	h3 {
		font-size: 1.75rem;
		font-weight: 600;
		letter-spacing: -0.03em;
		line-height: 1.15;
	}
	h3,
	.sum {
		font-variant-numeric: tabular-nums;
	}
	.to {
		display: grid;
		align-content: center;
		gap: 0.35rem;
		min-width: 0;
	}
	.to > :not(.address),
	.methods .muted,
	.panel > .muted {
		color: var(--ink-2);
		font-size: var(--small);
	}
	.address {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem 0.75rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	@container (min-width: 44rem) {
		article {
			grid-template-columns: minmax(7.5rem, auto) minmax(0, 1fr) auto;
			align-items: center;
		}
	}
	.note {
		min-width: 10rem;
	}
	.panel {
		display: grid;
		gap: 0.75rem;
	}
	.methods li {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto auto;
		align-items: center;
		gap: 0.75rem;
		padding-block: 0.75rem;
	}
	.methods strong {
		font-weight: 500;
	}
	dl {
		display: grid;
		gap: 0.15rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	dd {
		margin-bottom: 0.6rem;
	}
	.switch {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.two {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
		gap: 0.75rem;
	}
	.stack ~ :global(dialog) {
		--dialog: 32rem;
	}
</style>
