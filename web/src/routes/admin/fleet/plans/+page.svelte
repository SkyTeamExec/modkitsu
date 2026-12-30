<script lang="ts">
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { change, dollars, size } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	type Plan = (typeof data.plans)[number];
	const LIMITS = {
		nodes: 'Nodes',
		servers: 'Servers',
		listings: 'Listings in the server list',
		relay_players: 'Players at once through the relay',
		memory_per_server_mb: 'Memory per server (MB)',
		memory_total_mb: 'Memory of all servers (MB)',
		cpu_per_server_percent: 'CPU per server (100 is one core)',
		disk_per_server_mb: 'Disk per server (MB)',
		members_per_server: 'Members per server',
		schedules_per_server: 'Schedules per server',
		backups_per_server: 'Backups per server',
		databases_per_server: 'Databases per server',
		extra_ports_per_server: 'Extra ports per server',
		metric_retention_days: 'Days that measurements are kept'
	} as const;
	/** What people compare plans by; the rest is in the dialog. */
	const MAIN = ['nodes', 'servers', 'relay_players', 'memory_per_server_mb'] as const;
	const shown = (p: Plan, key: (typeof MAIN)[number]) => {
		const value = p.limits[key];
		if (value === undefined) return 'Unlimited';
		return key === 'memory_per_server_mb' ? size(value * 2 ** 20) : String(value);
	};

	let editing = $state<Plan | 'new' | null>(null);
	let plan = $derived(editing === 'new' ? null : editing);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const limits = Object.fromEntries(
			Object.keys(LIMITS).flatMap((key) => {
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
				period_months: Number(form.get('months'))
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
			</p>
			<p class="muted">{p.description}</p>
			<dl>
				{#each MAIN as key (key)}
					<div>
						<dt>{LIMITS[key].replace(' (MB)', '')}</dt>
						<dd>{shown(p, key)}</dd>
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
						{#each Object.entries(LIMITS) as [key, label] (key)}
							<Field {label}>
								{#snippet control(props)}
									<input
										name={key}
										type="number"
										min="0"
										placeholder="Unlimited"
										value={plan?.limits[key as keyof typeof LIMITS] ?? ''}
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
		grid-template-rows: auto auto auto 1fr auto;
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
		align-items: end;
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
