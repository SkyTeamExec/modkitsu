<script lang="ts">
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Earned from '#lib/components/Earned.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Select from '#lib/components/Select.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate } from '#lib/content.ts';
	import { change, dollars, size, userOf } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let o = $derived(data.overview);
	let month = $derived(o.income.at(-1)?.cents ?? 0);
	let year = $derived(o.income.reduce((sum, m) => sum + m.cents, 0));
	const soon = (date: string | null) => !!date && Date.parse(date) - Date.now() < 7 * 86_400_000;

	/** The dialog, for whom, and with which plan. */
	let giving = $state<{ who: string; plan: string } | null>(null);
	let sold = $derived(data.plans.filter((p) => p.active));
	let plan = $derived(sold.find((p) => p.id === giving?.plan));
	// A renewal goes on from the day the plan ends.
	let until = $derived.by(() => {
		if (!plan || plan.is_default) return '';
		const held = data.holders.find((h) => data.names[h.user_id] === giving?.who && h.plan_id === plan.id);
		const from = new Date(Math.max(Date.now(), Date.parse(held?.expires_at ?? '') || 0));
		const end = Date.UTC(from.getUTCFullYear(), from.getUTCMonth() + plan.period_months, from.getUTCDate());
		return new Date(end).toISOString().slice(0, 10);
	});
	const ask = (who = '', id = sold.find((p) => !p.is_default)?.id ?? sold[0]?.id ?? '') =>
		(giving = { who, plan: id });

	async function give(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const id = await userOf(form.get('who'));
		if (!id) return;
		const end = String(form.get('until') ?? '');
		const cents = Math.round(Number(form.get('paid') ?? 0) * 100);
		const body = {
			plan_id: form.get('plan'),
			...(end && { expires_at: new Date(`${end}T23:59:59Z`).toISOString() }),
			...(cents > 0 && { paid_cents: cents })
		};
		if (await change(data.csrf, 'PUT', `/v1/admin/fleet/users/${id}/plan`, body)) {
			giving = null;
			toast('The plan is given');
		}
	}
</script>

<div class="money">
	<section class="panel" aria-labelledby="income">
		<h2 id="income">Income from plans</h2>
		<p class="sum">{dollars(month)}</p>
		<p class="muted">this month, and {dollars(year)} in twelve months</p>
		<p class="muted">
			{o.holders}
			{o.holders === 1 ? 'person has' : 'people have'} a paid plan. {o.due_soon
				? `${o.due_soon} ${o.due_soon === 1 ? 'ends' : 'end'} within a week.`
				: 'None ends within a week.'}
		</p>
		<div class="row">
			<button class="primary" onclick={() => ask()}><Icon name="plus" />Record a payment</button>
			<a class="button" href="/admin/revenue">Income of the site</a>
		</div>
	</section>
	<Earned months={o.income.map((m) => [m.month, m.cents * 10_000])} />
</div>

<ul class="counts">
	<li class="panel">
		<Icon name="server" />
		<div>
			<strong>{o.servers_running} of {o.servers}</strong> servers run
			<span class={o.servers_crashed ? 'bad' : 'muted'}>{o.servers_crashed} crashed</span>
		</div>
	</li>
	<li class="panel">
		<Icon name="client" />
		<div>
			<strong>{o.nodes_online} of {o.nodes}</strong> nodes are online
			<span class="muted">{size(o.memory_mb * 2 ** 20)} given to servers</span>
		</div>
	</li>
	<li class="panel">
		<Icon name="link" />
		<div>
			<strong>{o.players}</strong>
			{o.players === 1 ? 'player' : 'players'} on relays now
			<span class="muted">{o.relays_online} of {o.relays} relays online</span>
		</div>
	</li>
	<li class="panel">
		<Icon name="people" />
		<div>
			<strong>{o.owners}</strong>
			{o.owners === 1 ? 'person hosts' : 'people host'} servers
			<span class="muted">{data.open ? 'Open to everyone' : 'Only for administrators'}</span>
		</div>
	</li>
</ul>

<section class="stack" aria-labelledby="holders">
	<h2 id="holders">Who has a plan</h2>
	{#if data.holders.length}
		<Table caption="Who has a plan" columns={['Person', 'Plan', 'Since', 'Ends', '']} items={data.holders}>
			{#snippet row(h)}
				{const name = $derived(data.names[h.user_id] ?? 'Unknown')}
				<td><a href="/users/{name}">{name}</a></td>
				<td data-label="Plan">{h.plan}</td>
				<td data-label="Since">{formatDate(h.given_at)}</td>
				<td data-label="Ends">
					{h.expires_at ? formatDate(h.expires_at) : 'Never'}
					{#if soon(h.expires_at)}<Badge tone="warn">Soon</Badge>{/if}
				</td>
				<td>
					<button onclick={() => ask(name, h.plan_id)}>
						Renew<span class="visually-hidden"> the plan of {name}</span>
					</button>
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="Nobody has a paid plan yet">
			<p>
				People pay for a plan in their settings, with PayPal. What someone paid you in another way is recorded
				here.
			</p>
		</EmptyState>
	{/if}
</section>

{#if data.payments.length}
	<section class="stack" aria-labelledby="payments">
		<h2 id="payments">Latest payments</h2>
		<Table
			caption="Latest payments"
			columns={['Person', 'Plan', 'Date', 'Paid', 'Amount']}
			items={data.payments}
		>
			{#snippet row(p)}
				{const name = $derived(p.user_id && data.names[p.user_id])}
				<td>
					{#if name}<a href="/users/{name}">{name}</a>{:else}Deleted account{/if}
				</td>
				<td data-label="Plan">{p.plan}</td>
				<td data-label="Date">{formatDate(p.paid_at)}</td>
				<td data-label="Paid">{p.online ? 'With PayPal' : 'Recorded by hand'}</td>
				<td data-label="Amount" class="amount">
					{dollars(p.cents)}
					{#if p.refunded_at}<Badge tone="warn">Refunded</Badge>{/if}
				</td>
			{/snippet}
		</Table>
	</section>
{/if}

<label class="panel open">
	<span>
		<strong>Open to everyone</strong>
		<span class="muted">While this is off, only administrators can use server hosting.</span>
	</span>
	<input
		type="checkbox"
		role="switch"
		checked={data.open}
		onchange={async (e) => {
			const open = e.currentTarget.checked;
			if (await change(data.csrf, 'PUT', '/v1/admin/fleet/settings', { open }))
				toast(open ? 'Server hosting is open' : 'Server hosting is closed');
			else e.currentTarget.checked = !open;
		}}
	/>
</label>

<div class="dialog">
	<Dialog bind:open={() => !!giving, (v) => !v && (giving = null)} title="Record a payment">
		{#if giving}
			<form class="stack" onsubmit={give}>
				<p class="muted">Their plan starts at once. On its last day the default plan applies again.</p>
				<Field label="User name">
					{#snippet control(props)}
						<input
							name="who"
							required
							autocomplete="off"
							spellcheck="false"
							bind:value={giving!.who}
							{...props}
						/>
					{/snippet}
				</Field>
				<Field label="Plan">
					{#snippet control(props)}
						<div onchange={(e) => (giving!.plan = (e.target as HTMLSelectElement).value)}>
							<Select
								name="plan"
								label="Plan"
								value={giving!.plan}
								options={sold.map((p) => ({ value: p.id, label: p.name }))}
								{...props}
							/>
						</div>
					{/snippet}
				</Field>
				<div class="pair">
					<Field label="Received, in US dollars" hint="0 gives it for free.">
						{#snippet control(props)}
							<input
								name="paid"
								type="number"
								min="0"
								step="0.01"
								required
								value={((plan?.price_cents ?? 0) / 100).toFixed(2)}
								{...props}
							/>
						{/snippet}
					</Field>
					<Field label="Last day" hint="Empty: without an end.">
						{#snippet control(props)}<input name="until" type="date" value={until} {...props} />{/snippet}
					</Field>
				</div>
				<div class="answers">
					<button type="button" onclick={() => (giving = null)}>Cancel</button>
					<button class="primary">Give the plan</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	h2 {
		font-size: 1.125rem;
	}
	section.stack {
		gap: 0.75rem;
	}
	.money {
		display: grid;
		gap: 1rem;
	}
	.money section {
		display: grid;
		align-content: center;
		gap: 0.6rem;
	}
	.sum {
		font-size: 2.5rem;
		font-weight: 600;
		line-height: 1.1;
	}
	.money .row {
		margin-top: 0.5rem;
	}
	@container (min-width: 52rem) {
		.money {
			grid-template-columns: 22rem minmax(0, 1fr);
		}
	}
	.counts {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(13rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	.counts li {
		display: flex;
		gap: 0.9rem;
		padding: 1rem 1.25rem;
	}
	.counts li > :global(svg) {
		flex: none;
		margin-top: 0.15rem;
		color: var(--link);
		font-size: 1.4rem;
	}
	.counts span {
		display: block;
		font-size: var(--small);
	}
	.bad {
		color: var(--bad);
	}
	.amount {
		font-variant-numeric: tabular-nums;
	}
	.open {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1.5rem;
		cursor: pointer;
	}
	.open strong {
		display: block;
		font-weight: 500;
	}
	.open input {
		flex: none;
	}
	.dialog {
		--dialog: 32rem;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(12rem, 100%), 1fr));
		gap: 1rem;
	}
</style>
