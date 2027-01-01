<script lang="ts">
	import { goto, refreshAll } from '$app/navigation';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Pills from '#lib/components/Pills.svelte';
	import Table from '#lib/components/Table.svelte';
	import type { components } from '#lib/api/schema.d.ts';
	import { formatDate } from '#lib/content.ts';
	import { change, dollars, leaveFor, send } from '#lib/fleet.ts';
	import { payWindow } from '#lib/pay.ts';
	import { offer } from '#lib/plans.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	type Plan = components['schemas']['fleetPlan'];
	type Invoice = components['schemas']['fleetInvoice'];
	const LIMITS = [
		['nodes', 'Nodes'],
		['servers', 'Servers'],
		['relay_players', 'Players at once through the relay']
	] as const;
	const STATES = {
		open: ['Not paid', 'warn'],
		paid: ['Paid', 'ok'],
		void: ['Cancelled', 'neutral'],
		refunded: ['Refunded', 'neutral']
	} as const;
	/** How many of what, as in "1 node". */
	const amount = (label: string, n?: number) =>
		(n === 1 ? label.replace(/^(\w+?)s\b/, '$1') : label).toLowerCase();
	const period = (months: number) =>
		months === 1 ? 'a month' : months === 12 ? 'a year' : `${months} months`;
	let billed = $state<'month' | 'year'>('month');
	let byYear = $derived(billed === 'year');
	let due = $derived(data.closed ? undefined : data.invoices.find((i) => i.status === 'open'));
	let paid = $derived(!data.closed && !data.plan.is_default);
	let buying = $state.raw<Plan | null>(null);
	let stopping = $state(false);
	let busy = $state(false);
	let checking = $state(false);

	/** The invoice that is being paid in the small window. */
	let waiting = $state('');
	const thank = (i: Invoice) => toast(`Paid. You have the ${i.plan} plan.`);

	/** Off to PayPal, which sends people back here. */
	async function pay(invoice: Pick<Invoice, 'id'>, win = payWindow(leaveFor)) {
		busy = true;
		const answer = await send<{ url: string }>(data.csrf, 'POST', `/v1/me/invoices/${invoice.id}/pay`);
		busy = false;
		if (!answer.ok) return win.close();
		win.go(answer.data.url);
		waiting = invoice.id;
	}
	async function buy() {
		const win = payWindow(leaveFor);
		busy = true;
		const body = { plan_id: buying!.id, yearly: offer(buying!, byYear).yearly };
		const answer = await send<Invoice>(data.csrf, 'POST', '/v1/me/subscription', body);
		busy = false;
		if (!answer.ok) return win.close();
		buying = null;
		await pay(answer.data, win);
		await refreshAll();
	}
	// The page stays while the other window pays, so it asks until the money is there.
	$effect(() => {
		const id = waiting;
		if (!id) return;
		const until = Date.now() + 10 * 60_000;
		const ask = async () => {
			if (Date.now() > until) return void (waiting = '');
			if (document.hidden) return;
			const path = `/v1/me/invoices/${id}/capture`;
			const answer = await send<Invoice>(data.csrf, 'POST', path);
			if (!answer.ok) return void (waiting = '');
			if (answer.data.status !== 'paid' || waiting !== id) return;
			waiting = '';
			thank(answer.data);
			await refreshAll();
		};
		const timer = setInterval(() => void ask(), 6000);
		addEventListener('focus', ask);
		return () => {
			clearInterval(timer);
			removeEventListener('focus', ask);
		};
	});
	async function check(id: string) {
		checking = true;
		const answer = await send<Invoice>(
			data.csrf,
			'POST',
			`/v1/me/invoices/${encodeURIComponent(id)}/capture`
		);
		checking = false;
		if (answer.ok)
			toast(
				answer.data.status === 'paid'
					? `Paid. You have the ${answer.data.plan} plan.`
					: 'Nothing is paid yet. If PayPal says it is, it shows up here soon.'
			);
		return answer.ok ? answer.data.status : undefined;
	}
	// Whoever comes back from PayPal has the invoice in the address.
	async function returned() {
		const id = page.url.searchParams.get('invoice');
		if (!id || data.closed) return;
		// In the small window itself there is nothing left to do once it is paid.
		if ((await check(id)) === 'paid' && window.opener) window.close();
		await goto('/settings/plan', { replaceState: true, reset: false, refreshAll: true });
	}
	onMount(() => void returned());
	$effect(() => {
		// In the sample, and wherever this page is already open, coming back loads nothing afresh.
		if (page.url.searchParams.has('invoice') && !checking) void returned();
	});
</script>

<Head title="Your plan" />

{#if data.closed}
	<EmptyState title="Server hosting is not open yet">
		<p>Plans are for running your own servers from ModKitsu, which will be switched on later.</p>
	</EmptyState>
{:else}
	<div role="status">
		{#if checking}<Notice><p>Asking PayPal about your payment…</p></Notice>{/if}
	</div>
	{#if due && !checking}
		<section class="panel due" aria-labelledby="due">
			<div>
				<h2 id="due">{dollars(due.cents)} for the {due.plan} plan</h2>
				<p class="muted">
					{due.plan_id === data.plan.id
						? `Pay before ${formatDate(due.due_at)} to keep it for ${period(due.period_months)} more.`
						: `It begins as soon as this is paid. The invoice waits until ${formatDate(due.due_at)}.`}
				</p>
			</div>
			<div class="row">
				<button disabled={busy} onclick={async () => (await check(due!.id), refreshAll())}>
					I have paid
				</button>
				<button class="primary" disabled={busy || !data.plan.payments} onclick={() => pay(due!)}>
					Pay with PayPal
				</button>
			</div>
		</section>
	{/if}

	<section class="panel now" aria-labelledby="now">
		<div class="row top">
			<div>
				<h2 id="now">You have the {data.plan.name} plan</h2>
				<p class="muted">
					{#if !paid}It is free and does not end.
					{:else if !data.plan.expires_at}It does not end, and there is nothing to pay.
					{:else if data.plan.renews}Paid until {formatDate(data.plan.expires_at)}. A week before, you get an
						invoice for the next period. Nothing is ever charged by itself.
					{:else}It ends on {formatDate(data.plan.expires_at)}, and then the free plan applies.{/if}
				</p>
			</div>
			{#if paid && data.plan.renews && data.plan.expires_at}
				<button class="danger" onclick={() => (stopping = true)}>Stop renewing</button>
			{/if}
		</div>
		<dl>
			{#each LIMITS as [key, label] (key)}
				{const limit = $derived(data.plan.limits[key])}
				{const used = $derived(data.plan.usage?.[key])}
				<div>
					<dt>{label}</dt>
					<dd>
						{used === undefined ? (limit ?? 'Unlimited') : `${used} of ${limit ?? 'any number'}`}
					</dd>
					{#if used !== undefined && limit}
						<dd class="bar" aria-hidden="true">
							<i class={{ full: used >= limit }} style:width="{Math.min(100, (used / limit) * 100)}%"></i>
						</dd>
					{/if}
				</div>
			{/each}
		</dl>
	</section>

	<section class="stack" aria-labelledby="plans">
		<div>
			<h2 id="plans">Plans</h2>
			<p class="muted">
				Your servers run on your own machines, so memory, processor and storage are never limited.
			</p>
		</div>
		{#if !data.plan.payments}
			<Notice><p>Paying is not set up on this site yet, so only the free plan can be chosen.</p></Notice>
		{/if}
		{#if data.plans.some((p) => p.year_price_cents)}
			<div class="needs-js billed">
				<Pills
					label="Billed"
					bind:value={billed}
					options={[
						['month', 'Monthly'],
						['year', 'Yearly']
					]}
				/>
			</div>
		{/if}
		<ul class="plans">
			{#each data.plans as p (p.id)}
				{const mine = $derived(p.id === data.plan.id)}
				<li class={['panel', { mine }]}>
					<div class="row name">
						<h3>{p.name}</h3>
						{#if mine}<Badge>Yours</Badge>{/if}
					</div>
					{const o = $derived(offer(p, byYear))}
					<div>
						<p class="price">
							<strong>{o.cents ? dollars(o.cents) : 'Free'}</strong>
							{#if o.cents < o.before}
								<s class="muted"><span class="visually-hidden">Before </span>{dollars(o.before)}</s>
							{/if}
							{#if p.price_cents}<span class="muted">for {period(o.months)}</span>{/if}
						</p>
						{#if o.cents < o.before}
							<p class="sale">
								{p.discount_percent}% off{#if p.discount_until}
									until {formatDate(p.discount_until)}{/if}
							</p>
						{/if}
						{#if o.saved}
							<p class="sale">{o.saved}% less than month by month</p>
						{:else if byYear && p.price_cents && !o.yearly}
							<p class="muted">Not sold by the year</p>
						{/if}
					</div>
					<p class="muted">{p.description}</p>
					<ul class="gives">
						{#each LIMITS as [key, label] (key)}
							<li>
								<Icon name="check" /><b>{p.limits[key] ?? 'Unlimited'}</b>
								{amount(label, p.limits[key])}
							</li>
						{/each}
					</ul>
					{#if p.price_cents && !(mine && !data.plan.expires_at)}
						<button
							class={{ primary: !mine }}
							disabled={!data.plan.payments || busy}
							onclick={() => (buying = p)}
						>
							{mine ? 'Pay for longer' : 'Choose'}<span class="visually-hidden"> {p.name}</span>
						</button>
					{/if}
				</li>
			{/each}
		</ul>
	</section>

	{#if data.invoices.length}
		<section class="stack" aria-labelledby="invoices">
			<h2 id="invoices">Invoices</h2>
			<Table caption="Invoices" columns={['Date', 'Plan', 'Period', 'Amount', 'State']} items={data.invoices}>
				{#snippet row(i)}
					{const [label, tone] = $derived(STATES[i.status])}
					<td>{formatDate(i.created_at)}</td>
					<td data-label="Plan">{i.plan}</td>
					<td data-label="Period">{i.period_months === 1 ? 'A month' : `${i.period_months} months`}</td>
					<td data-label="Amount">{dollars(i.cents)}</td>
					<td data-label="State">
						<Badge {tone}>{label}</Badge>
						{#if i.paid_at}<span class="muted">{formatDate(i.paid_at)}</span>{/if}
					</td>
				{/snippet}
			</Table>
		</section>
	{/if}
	<p><a href="/servers">Go to your servers</a></p>

	<div class="small">
		<Dialog
			bind:open={() => !!buying, (v) => !v && (buying = null)}
			title={buying ? `The ${buying.name} plan` : ''}
		>
			{#if buying}
				{const same = $derived(buying.id === data.plan.id)}
				{const o = $derived(offer(buying, byYear))}
				<div class="stack">
					<p>
						<strong>{dollars(o.cents)}</strong> for {period(o.months)}, paid at PayPal.
						{#if same}It is added after what you have already paid for.
						{:else if paid}It begins as soon as it is paid. What is left of your {data.plan.name} plan is turned
							into time of this one, by its price.
						{:else}It begins as soon as it is paid.{/if}
					</p>
					<p class="muted">
						It does not renew by itself: you get an invoice a week before it ends, and you decide whether to
						pay it.
					</p>
					<div class="answers">
						<button onclick={() => (buying = null)}>Cancel</button>
						<button class="primary" disabled={busy} onclick={buy}>
							{busy ? 'One moment…' : 'Go to PayPal'}
						</button>
					</div>
				</div>
			{/if}
		</Dialog>
		<Dialog bind:open={stopping} title="Stop renewing?">
			<div class="stack">
				<p>
					You keep the {data.plan.name} plan {#if data.plan.expires_at}until {formatDate(
							data.plan.expires_at
						)}{/if} and get no more invoices. After that the free plan applies. Nothing you made is deleted.
				</p>
				<div class="answers">
					<button onclick={() => (stopping = false)}>Go on renewing</button>
					<button
						class="destroy"
						onclick={async () => {
							if (await change(data.csrf, 'DELETE', '/v1/me/subscription')) stopping = false;
						}}
					>
						Stop renewing
					</button>
				</div>
			</div>
		</Dialog>
	</div>
{/if}

<style>
	section.stack {
		gap: 0.75rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	[role='status']:empty {
		display: none;
	}
	.due,
	.top {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1rem 1.5rem;
	}
	.due {
		border-color: var(--accent);
	}
	.due > :first-child,
	.top > :first-child {
		flex: 1 1 18rem;
	}
	.now {
		display: grid;
		gap: 1.25rem;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(13rem, 100%), 1fr));
		gap: 1rem 2rem;
	}
	dl div {
		display: flex;
		flex-wrap: wrap;
		align-content: start;
		justify-content: space-between;
		gap: 0.4rem 1rem;
		font-size: var(--small);
	}
	dt {
		color: var(--ink-2);
	}
	dd {
		font-variant-numeric: tabular-nums;
	}
	.bar {
		flex-basis: 100%;
		height: 0.4rem;
		overflow: hidden;
		border-radius: 99rem;
		background: var(--line);
	}
	.bar i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: var(--accent);
	}
	.bar .full {
		background: var(--warn);
	}
	.plans {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	.plans > li {
		display: grid;
		grid-template-rows: auto auto auto 1fr auto;
		gap: 0.75rem;
	}
	.billed {
		display: grid;
	}
	.price {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.5rem;
	}
	.sale {
		color: var(--ok);
		font-size: var(--small);
		font-weight: 500;
	}
	.mine {
		border-color: var(--line-strong);
	}
	.plans strong {
		font-size: 1.75rem;
	}
	.gives {
		display: grid;
		align-content: start;
		gap: 0.4rem;
		padding: 0;
		list-style: none;
	}
	.gives li {
		display: flex;
		align-items: baseline;
		gap: 0.5rem;
	}
	.gives b {
		flex: none;
		font-weight: 600;
	}
	.gives :global(svg) {
		flex: none;
		align-self: center;
		color: var(--ok);
	}
	.small {
		--dialog: 32rem;
	}
</style>
