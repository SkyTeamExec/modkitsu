<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Transactions from '#lib/components/Transactions.svelte';
	import Withdraw from '#lib/components/Withdraw.svelte';
	import { formatDate, formatMoney } from '#lib/content.ts';

	let { data, form } = $props();
	let asked = $derived(form && 'withdraw' in form ? form.withdraw : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	let open = $state(false);
	// A request that was accepted leads here again.
	afterNavigate(() => (open = false));

	/** The parts of the balance, as they stand in the list and in the bar. */
	let parts = $derived([
		{ label: 'Available now', amount: data.available, kind: 'now' },
		...data.pending.map((p) => ({
			...{ label: `Available on ${formatDate(p.date)}`, amount: p.amount_micros, kind: 'later' }
		})),
		...(data.processing ? [{ label: 'Being sent to you', amount: data.processing, kind: 'sent' }] : [])
	]);
	const width = 1000;
	const gap = 4;
	let bar = $derived.by(() => {
		const shown = parts.filter((p) => p.amount > 0);
		const sum = shown.reduce((all, p) => all + p.amount, 0);
		const room = width - gap * (shown.length - 1);
		let x = 0;
		return shown.map((p) => {
			const piece = { ...p, x, width: (p.amount / sum) * room };
			x += piece.width + gap;
			return piece;
		});
	});
	let least = $derived(Math.min(...data.methods.map((m) => m.minimum_micros)));
	let ready = $derived(data.verified && data.methods.length > 0 && data.available >= least);
</script>

<Head title="Revenue" />

{#snippet withdraw(oncancel?: () => void)}
	{#key data.asking}
		<Withdraw
			methods={data.methods}
			available={data.available}
			request={data.request}
			form={asked}
			{oncancel}
		/>
	{/key}
{/snippet}

<!-- The patterns that the bar and the list share. -->
<svg class="defs" aria-hidden="true">
	<defs>
		<pattern id="later" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
			<rect width="8" height="8" class="ground" /><rect width="4" height="8" class="later" />
		</pattern>
		<pattern id="sent" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(-45)">
			<rect width="8" height="8" class="ground" /><rect width="3" height="8" class="sent" />
		</pattern>
	</defs>
</svg>

<div class="stack narrow">
	<h1>Revenue</h1>
	<section class="panel" aria-label="Balance">
		<p class="total">{formatMoney(data.total)}</p>
		{#if bar.length}
			<!-- The list below says the same in words. -->
			<svg class="bar" viewBox="0 0 {width} 14" preserveAspectRatio="none" aria-hidden="true">
				{#each bar as p (p.label)}
					<rect class={p.kind} x={p.x} width={p.width} height="14">
						<title>{p.label}: {formatMoney(p.amount)}</title>
					</rect>
				{/each}
			</svg>
		{/if}
		<dl>
			{#each parts as p (p.label)}
				<div>
					<dt>
						<svg class="swatch" viewBox="0 0 14 14" aria-hidden="true">
							<rect class={p.kind} width="14" height="14" rx="3" />
						</svg>
						{p.label}
					</dt>
					<dd>{formatMoney(p.amount)}</dd>
				</div>
			{/each}
		</dl>
		{#if data.pending.length}
			<p class="muted">
				The revenue of a month can be withdrawn 60 days after the month has ended. Until then a settlement can
				still be corrected.
			</p>
		{/if}
	</section>

	<h2>Withdraw</h2>
	{#if data.asking && ready}
		<section class="panel" aria-label="Withdraw">{@render withdraw()}</section>
	{:else if ready}
		<a
			class="panel card"
			href="/revenue?withdraw"
			onclick={(e) => {
				if (e.ctrlKey || e.metaKey || e.shiftKey) return;
				e.preventDefault();
				open = true;
			}}
		>
			<Icon name="upload" />
			<span>
				<strong>Withdraw</strong>
				<span class="muted">
					Send your available balance to {data.methods.length > 1 ? 'a method you choose' : 'yourself'}.
				</span>
			</span>
			<Icon name="right" />
		</a>
		<div class="small">
			<Dialog bind:open title="Withdraw">
				{#if open}{@render withdraw(() => (open = false))}{/if}
			</Dialog>
		</div>
	{:else}
		<section class="panel why">
			{#if !data.methods.length}
				<p>Withdrawals are not open yet. What you earn stays in your balance.</p>
			{:else if !data.verified}
				<p>Protect your money first: withdrawing needs two-factor authentication.</p>
				<a class="button" href="/settings/security">Set up two-factor authentication</a>
			{:else}
				<p>You can withdraw once {formatMoney(least)} is available.</p>
			{/if}
		</section>
	{/if}

	<div class="row head">
		<h2 id="transactions">Transactions</h2>
		{#if data.items.length}<a href="/revenue/transactions">See all</a>{/if}
	</div>
	<Problem {problem} />
	{#if data.items.length}
		<Transactions items={data.items} labelledby="transactions" />
	{:else}
		<EmptyState title="Nothing earned yet">
			<p>When the revenue of a month is divided and your projects were viewed, your part appears here.</p>
		</EmptyState>
	{/if}
	<p class="muted">
		Creators share the ad revenue of a month by the page views of their projects.
		<a href="/legal/rewards-info">Rewards explained</a>
	</p>
</div>

<style>
	.defs {
		position: absolute;
		width: 0;
		height: 0;
	}
	.total {
		font-size: clamp(2.25rem, 7cqw, 3.25rem);
		font-weight: 600;
		letter-spacing: -0.03em;
		line-height: 1.15;
		overflow-wrap: anywhere;
	}
	.bar {
		display: block;
		width: 100%;
		height: 0.875rem;
		margin: 1rem 0 0.5rem;
		border-radius: 0.3rem;
	}
	.now {
		fill: var(--ok);
	}
	.bar .later,
	.swatch .later {
		fill: url('#later');
	}
	.bar .sent,
	.swatch .sent {
		fill: url('#sent');
	}
	pattern .ground {
		fill: var(--hover);
	}
	pattern .later {
		fill: var(--ok);
	}
	pattern .sent {
		fill: var(--ink-2);
	}
	dl > div {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.7rem 0;
	}
	dl > div + div {
		border-top: 1px solid var(--line);
	}
	dt {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	dd {
		font-weight: 500;
		font-variant-numeric: tabular-nums;
	}
	.swatch {
		flex: none;
		width: 0.875rem;
		height: 0.875rem;
	}
	.muted {
		font-size: var(--small);
	}
	h2 {
		margin-top: 0.75rem;
	}
	.card {
		display: flex;
		align-items: center;
		gap: 1rem;
		color: inherit;
		text-decoration: none;
	}
	.card:hover {
		background: var(--hover);
	}
	.card > span {
		display: grid;
		flex: 1;
		min-width: 0;
	}
	.card strong {
		font-weight: 500;
	}
	.small {
		--dialog: 32rem;
	}
	.why {
		display: grid;
		justify-items: start;
		gap: 0.75rem;
	}
	.head {
		align-items: baseline;
		justify-content: space-between;
	}
	@media (forced-colors: active) {
		.now {
			fill: CanvasText;
		}
	}
</style>
