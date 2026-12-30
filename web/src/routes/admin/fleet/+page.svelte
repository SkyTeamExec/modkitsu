<script lang="ts">
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import { change } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	const LIMITS = {
		nodes: 'Nodes',
		servers: 'Servers',
		listings: 'Listings in the server list',
		relay_players: 'Players at once through the relay',
		memory_per_server_mb: 'Memory per server (MB)',
		memory_total_mb: 'Memory of all servers (MB)',
		cpu_per_server_percent: 'CPU per server (percent, 100 is one core)',
		disk_per_server_mb: 'Disk per server (MB)',
		members_per_server: 'Members per server',
		schedules_per_server: 'Schedules per server',
		backups_per_server: 'Backups per server',
		databases_per_server: 'Databases per server',
		extra_ports_per_server: 'Extra ports per server',
		metric_retention_days: 'Days that measurements are kept'
	} as const;

	async function save(e: SubmitEvent, id?: string) {
		e.preventDefault();
		const element = e.currentTarget as HTMLFormElement;
		const form = new FormData(element);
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
			...(id && { active: form.get('active') === 'on' })
		};
		if (
			await change(
				data.csrf,
				id ? 'PATCH' : 'POST',
				id ? `/v1/admin/fleet/plans/${id}` : '/v1/admin/fleet/plans',
				body
			)
		) {
			toast('Saved');
			if (!id) element.reset();
		}
	}

	async function give(e: SubmitEvent) {
		e.preventDefault();
		const element = e.currentTarget as HTMLFormElement;
		const form = new FormData(element);
		const found = await fetch(`/v1/users/${encodeURIComponent(String(form.get('who')).trim())}`);
		if (!found.ok) return toast('There is nobody with this user name.');
		const { id } = await found.json();
		const until = String(form.get('until'));
		const body = {
			plan_id: form.get('plan'),
			...(until && { expires_at: new Date(`${until}T23:59:59Z`).toISOString() })
		};
		if (await change(data.csrf, 'PUT', `/v1/admin/fleet/users/${id}/plan`, body)) {
			toast('The plan is given');
			element.reset();
		}
	}
</script>

<Head title="Server platform" />

{#snippet fields(plan?: (typeof data.plans)[number])}
	<Field label="Name">
		{#snippet control(props)}<input
				name="name"
				required
				maxlength="40"
				value={plan?.name ?? ''}
				{...props}
			/>{/snippet}
	</Field>
	<Field label="Description">
		{#snippet control(props)}<input
				name="description"
				maxlength="500"
				value={plan?.description ?? ''}
				{...props}
			/>{/snippet}
	</Field>
	<div class="limits">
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
{/snippet}

<div class="stack">
	<h1>Server platform</h1>
	<label class="row panel">
		<input
			type="checkbox"
			role="switch"
			checked={data.open}
			onchange={(e) =>
				change(data.csrf, 'PUT', '/v1/admin/fleet/settings', { open: e.currentTarget.checked })}
		/>
		<span>Open to everyone. While off, only administrators can use server hosting.</span>
	</label>

	<form class="stack panel" onsubmit={give}>
		<h2>Give a plan to someone</h2>
		<p class="muted">
			For a payment that was received. The plan ends by itself on the date, and the default plan applies
			again.
		</p>
		<Field label="User name">
			{#snippet control(props)}<input name="who" required autocomplete="off" {...props} />{/snippet}
		</Field>
		<Field label="Plan">
			{#snippet control(props)}
				<select name="plan" {...props}>
					{#each data.plans.filter((p) => p.active) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
				</select>
			{/snippet}
		</Field>
		<Field label="Until" hint="Empty: without an end.">
			{#snippet control(props)}<input name="until" type="date" {...props} />{/snippet}
		</Field>
		<div class="row"><button class="primary">Give the plan</button></div>
	</form>

	<h2>Plans</h2>
	{#each data.plans as p (p.id)}
		<details class="panel">
			<summary>
				{p.name}{p.is_default ? ' (everyone has it without paying)' : ''}{p.active
					? ''
					: ' (no longer given)'}
			</summary>
			<form class="stack" onsubmit={(e) => save(e, p.id)}>
				{@render fields(p)}
				<label class="row">
					<input type="checkbox" name="active" checked={p.active} disabled={p.is_default} />
					<span>Can be given to people</span>
				</label>
				<div class="row"><button class="primary">Save</button></div>
			</form>
		</details>
	{/each}
	<details class="panel">
		<summary>New plan</summary>
		<form class="stack" onsubmit={(e) => save(e)}>
			{@render fields()}
			<div class="row"><button class="primary">Add the plan</button></div>
		</form>
	</details>
</div>

<style>
	.limits {
		display: grid;
		gap: 0.75rem;
		grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr));
		align-items: end;
	}
</style>
