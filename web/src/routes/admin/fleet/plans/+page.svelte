<script lang="ts">
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { formatDate } from '#lib/content.ts';
	import { change, dollars } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	type Plan = (typeof data.plans)[number];
	const LIMITS = {
		nodes: 'Nodes',
		servers: 'Servers',
		relay_players: 'Players at once through the relay'
	} as const;
	const KEYS = Object.keys(LIMITS) as (keyof typeof LIMITS)[];

	let editing = $state<Plan | 'new' | null>(null);
	let plan = $derived(editing === 'new' ? null : editing);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const limits = Object.fromEntries(
			KEYS.flatMap((key) => {
				const value = String(form.get(key) ?? '').trim();
				return value ? [[key, Number(value)]] : [];
			})
		);
		const body = {
			name: form.get('name'),
			description: form.get('description'),
			limits,
			...(!plan?.is_default && {
				price_cents: Math.round(Number(form.get('price')) * 100),
				period_months: Number(form.get('months')),
				year_price_cents: Math.round(Number(form.get('year_price')) * 100),
				discount_percent: Number(form.get('discount')),
				// To the end of that day, where the administrator is.
				discount_until: form.get('until')
					? new Date(`${form.get('until')}T23:59:59`).toISOString()
					: undefined
			}),
			...(plan && { active: plan.is_default || form.get('active') === 'on' })
		};
		const [method, path] = plan ? (['PATCH', `/${plan.id}`] as const) : (['POST', ''] as const);
		if (await change(data.csrf, method, `/v1/admin/fleet/plans${path}`, body)) {
			toast(plan ? 'Saved' : 'The plan is added');
			editing = null;
		}
	}
</script>

<div class="row top">
	<p class="muted">What people may use. Everyone without a paid plan has the default one.</p>
	<button class="primary" onclick={() => (editing = 'new')}><Icon name="plus" />New plan</button>
</div>

<ul class="plans">
	{#each data.plans as p (p.id)}
		<li class="panel">
			<div class="row name">
				<h2>{p.name}</h2>
				{#if p.is_default}<Badge>Default</Badge>{:else if !p.active}<Badge tone="warn">
						No longer given
					</Badge>{/if}
			</div>
			<p class="price">
				<strong>{p.price_cents ? dollars(p.price_cents) : 'Free'}</strong>
				{#if p.price_cents}
					<span class="muted">for {p.period_months === 1 ? 'a month' : `${p.period_months} months`}</span>
				{/if}
				{#if p.year_price_cents}<span class="muted">or {dollars(p.year_price_cents)} a year</span>{/if}
			</p>
			{#if p.sale_cents < p.price_cents || p.sale_year_cents < p.year_price_cents}
				<p>
					<Badge>
						{p.discount_percent}% off{#if p.discount_until}
							until {formatDate(p.discount_until)}{/if}
					</Badge>
				</p>
			{:else if p.discount_percent}
				<p><Badge tone="neutral">Discount over</Badge></p>
			{/if}
			<p class="muted">{p.description}</p>
			<dl>
				{#each KEYS as key (key)}
					<div>
						<dt>{LIMITS[key]}</dt>
						<dd>{p.limits[key] ?? 'Unlimited'}</dd>
					</div>
				{/each}
			</dl>
			<div class="row foot">
				<span class="muted">
					{p.is_default
						? 'Everyone without another'
						: `${p.holders} ${p.holders === 1 ? 'person has' : 'people have'} it`}
				</span>
				<button onclick={() => (editing = p)}>
					<Icon name="edit" />Edit<span class="visually-hidden"> {p.name}</span>
				</button>
			</div>
		</li>
	{/each}
</ul>

<div class="dialog">
	<Dialog
		bind:open={() => !!editing, (v) => !v && (editing = null)}
		title={plan ? `Edit ${plan.name}` : 'New plan'}
	>
		{#if editing}
			<form class="stack" onsubmit={save}>
				<div class="fields">
					<Field label="Name">
						{#snippet control(props)}
							<input name="name" required maxlength="40" value={plan?.name ?? ''} {...props} />
						{/snippet}
					</Field>
					{#if !plan?.is_default}
						<Field label="Price in US dollars">
							{#snippet control(props)}
								<input
									name="price"
									type="number"
									min="0"
									step="0.01"
									required
									value={((plan?.price_cents ?? 0) / 100).toFixed(2)}
									{...props}
								/>
							{/snippet}
						</Field>
						<Field label="For how many months">
							{#snippet control(props)}
								<input
									name="months"
									type="number"
									min="1"
									max="36"
									required
									value={plan?.period_months ?? 1}
									{...props}
								/>
							{/snippet}
						</Field>
						<Field label="Price for a year" hint="In US dollars. 0: not sold by the year.">
							{#snippet control(props)}
								<input
									name="year_price"
									type="number"
									min="0"
									step="0.01"
									required
									value={((plan?.year_price_cents ?? 0) / 100).toFixed(2)}
									{...props}
								/>
							{/snippet}
						</Field>
						<Field label="Discount in percent" hint="Off both prices. 0: none.">
							{#snippet control(props)}
								<input
									name="discount"
									type="number"
									min="0"
									max="90"
									required
									value={plan?.discount_percent ?? 0}
									{...props}
								/>
							{/snippet}
						</Field>
						<Field label="Discount ends on" hint="Empty: until you take it off.">
							{#snippet control(props)}
								<input
									name="until"
									type="date"
									value={plan?.discount_until ? new Date(plan.discount_until).toLocaleDateString('sv') : ''}
									{...props}
								/>
							{/snippet}
						</Field>
					{/if}
				</div>
				<Field label="Description">
					{#snippet control(props)}
						<input name="description" maxlength="500" value={plan?.description ?? ''} {...props} />
					{/snippet}
				</Field>
				<fieldset>
					<legend>Limits</legend>
					<p class="muted">Empty means unlimited.</p>
					<div class="fields">
						{#each KEYS as key (key)}
							<Field label={LIMITS[key]}>
								{#snippet control(props)}
									<input
										name={key}
										type="number"
										min="0"
										placeholder="Unlimited"
										value={plan?.limits[key] ?? ''}
										{...props}
									/>
								{/snippet}
							</Field>
						{/each}
					</div>
				</fieldset>
				{#if plan && !plan.is_default}
					<label class="choice">
						<input type="checkbox" name="active" checked={plan.active} />
						<span>Can be given to people</span>
					</label>
				{/if}
				<div class="answers">
					<button type="button" onclick={() => (editing = null)}>Cancel</button>
					<button class="primary">{plan ? 'Save changes' : 'Add the plan'}</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	.top {
		justify-content: space-between;
	}
	.plans {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(19rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-rows: auto auto auto auto 1fr auto;
		gap: 0.75rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.price strong {
		font-size: 1.75rem;
	}
	dl div {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.45rem 0;
		border-top: 1px solid var(--line);
	}
	dd {
		flex: none;
	}
	dt {
		color: var(--ink-2);
	}
	.foot {
		justify-content: space-between;
	}
	.foot .muted {
		font-size: var(--small);
	}
	.dialog {
		--dialog: 48rem;
	}
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(13rem, 100%), 1fr));
		align-items: start;
		gap: 0.9rem 1rem;
	}
	fieldset {
		display: grid;
		gap: 0.6rem;
	}
	legend {
		font-weight: 500;
	}
</style>
