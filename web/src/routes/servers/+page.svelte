<script lang="ts">
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Finder from '#lib/components/Finder.svelte';
	import Flag from '#lib/components/Flag.svelte';
	import Head from '#lib/components/Head.svelte';
	import HostCard from '#lib/components/HostCard.svelte';
	import HostCards from '#lib/components/HostCards.svelte';
	import HostsHead from '#lib/components/HostsHead.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Pill from '#lib/components/Pill.svelte';
	import { now } from '#lib/beats.svelte.ts';
	import { change, size, software, STATUS_FILTER, watch, whereabouts } from '#lib/fleet.ts';

	let { data } = $props();
	let made = $derived(data.closed ? false : !!Object.keys(data.nodes).length);
	/** A handful is found at a glance. */
	let many = $derived(!data.closed && (!!data.next || data.servers.length > 6 || !!page.url.search));
	let filters = $derived([
		STATUS_FILTER,
		...(!data.closed && Object.keys(data.nodes).length > 1
			? [
					{
						name: 'node_id',
						label: 'Node',
						options: [
							{ value: '', label: 'Any node' },
							...Object.entries(data.nodes).map(([value, label]) => ({ value, label }))
						]
					}
				]
			: [])
	]);
</script>

<Head title="Your servers" />

{#if data.closed}
	<div class="stack">
		<h1>Your servers</h1>
		<EmptyState title="Server hosting is not open yet">
			<p>Running your own servers from ModKitsu will be switched on later.</p>
		</EmptyState>
	</div>
{:else}
	{const limit = $derived(data.plan.limits.servers)}
	<div class="stack" {@attach watch(10)}>
		<HostsHead
			title="Your servers"
			lead={limit === undefined
				? `${data.plan.name} plan`
				: `${data.plan.name} plan: ${data.plan.usage?.servers ?? 0} of ${limit} ${limit === 1 ? 'server' : 'servers'} in use`}
		>
			<div class="row">
				<a class="button" href="/settings/plan">Your plan</a>
				{#if made}<a class="button primary" href="/servers/new"><Icon name="plus" />New server</a>{/if}
			</div>
		</HostsHead>

		{#each data.invitations as i (i.id)}
			<div class="panel invited">
				<p>You are invited as {i.role} of the {i.scope} <strong>{i.name}</strong>.</p>
				<div class="row">
					<button
						class="primary"
						onclick={() => change(data.csrf, 'POST', `/v1/me/server-invitations/${i.id}/accept`)}
					>
						Accept
					</button>
					<button
						class="danger"
						onclick={() => change(data.csrf, 'DELETE', `/v1/me/server-invitations/${i.id}`)}
					>
						Decline
					</button>
				</div>
			</div>
		{/each}

		{#if many}<Finder label="Name of a server" {filters} />{/if}
		{#if data.servers.length}
			<HostCards>
				{#each data.servers.map(now) as s (s.id)}
					{const up = $derived(['starting', 'running'].includes(s.status))}
					<HostCard
						id={s.id}
						href="/servers/{s.id}"
						name={s.name}
						status={s.status}
						loader={s.loader}
						meters={[
							{
								label: 'Memory',
								value: up ? s.memory_used_mb : 0,
								max: s.memory_mb,
								say: `${size((up ? s.memory_used_mb : 0) * 2 ** 20)} of ${size(s.memory_mb * 2 ** 20)}`
							}
						]}
					>
						{#snippet facts()}
							<Pill>{software(s)}</Pill>
							{#if s.country}<Pill><Flag code={s.country} />{whereabouts(s.country)}</Pill>{/if}
							<Pill>
								<Icon name={s.relay ? 'link' : 'globe'} />{s.relay ? 'Relay' : `Port ${s.port}`}
							</Pill>
							{#if data.nodes[s.node_id]}<Pill><Icon name="client" />{data.nodes[s.node_id]}</Pill>{/if}
						{/snippet}
						{#snippet action()}
							{#if s.permissions?.includes('power')}
								<button
									class={{ primary: !up }}
									disabled={!up && !['stopped', 'crashed'].includes(s.status)}
									onclick={() =>
										change(data.csrf, 'POST', `/v1/servers/${s.id}/power`, { action: up ? 'stop' : 'start' })}
								>
									<Icon name={up ? 'stop' : 'play'} />{up ? 'Stop' : 'Start'}
									<span class="visually-hidden">{s.name}</span>
								</button>
							{/if}
							{#if s.permissions?.includes('console.read')}
								<a class="button" href="/servers/{s.id}/console">
									<Icon name="code" />Console<span class="visually-hidden"> of {s.name}</span>
								</a>
							{/if}
						{/snippet}
					</HostCard>
				{/each}
			</HostCards>
			<Pages next={data.next} />
		{:else if page.url.search}
			<EmptyState title="No server like that"><p>Try less of the name, or another status.</p></EmptyState>
		{:else if made}
			<EmptyState title="No server yet">
				<p>Your node is ready. Choose the software, the version and how much memory it may use.</p>
				<a class="button primary" href="/servers/new"><Icon name="plus" />New server</a>
			</EmptyState>
		{:else}
			<EmptyState title="Start with a machine of yours">
				<p>
					Servers run on your own Linux machine: a VPS, a computer at home, or WSL on Windows. Add it as a
					node, then make a server on it. Your worlds stay there.
				</p>
				<a class="button primary" href="/nodes?add"><Icon name="plus" />Add a node</a>
			</EmptyState>
		{/if}
	</div>
{/if}

<style>
	.invited {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
		padding: 1rem 1.25rem;
	}
</style>
