<script lang="ts">
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Finder from '#lib/components/Finder.svelte';
	import HostIcon from '#lib/components/HostIcon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Status from '#lib/components/Status.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatAgo } from '#lib/content.ts';
	import { ONLINE_FILTER, size } from '#lib/fleet.ts';

	let { data } = $props();
	const mb = (n: number | undefined) => size((n ?? 0) * 2 ** 20);
</script>

{#snippet owner(id: string)}
	{const name = $derived(data.names[id])}
	<p class="muted">
		{#if name && name !== id}<a href="/users/{name}">{name}</a>{:else}Owner unknown{/if}
	</p>
{/snippet}

<div class="list">
	<Finder label="Name of a node" owner filters={[ONLINE_FILTER]} />
	{#if data.items.length}
		<Table
			caption="Nodes"
			columns={['Node', 'Status', 'Servers', 'Processor', 'Memory', 'Disk', 'System']}
			items={data.items}
		>
			{#snippet row(n)}
				{const usage = $derived(n.online ? n.usage : null)}
				<td>
					<div class="named">
						<HostIcon />
						<div><strong title={n.name}>{n.name}</strong>{@render owner(n.owner_id)}</div>
					</div>
				</td>
				<td data-label="Status">
					<Status status={n.online ? 'online' : 'offline'} />
					{#if !n.online}
						<p class="muted">{n.last_seen_at ? formatAgo(n.last_seen_at) : 'Never seen'}</p>
					{/if}
				</td>
				<td data-label="Servers">
					{#if n.servers}
						<a href="/admin/fleet/servers?node_id={n.id}">
							{n.servers}<span class="visually-hidden"> on {n.name}</span>
						</a>
					{:else}0{/if}
				</td>
				<td data-label="Processor">
					{usage ? `${Math.round(usage.cpu_percent ?? 0)}% of ${n.info?.cpus ?? 0}` : 'Not known'}
				</td>
				<td data-label="Memory">
					{usage ? `${mb(usage.memory_used_mb)} of ${mb(n.info?.memory_mb)}` : 'Not known'}
				</td>
				<td data-label="Disk">
					{usage
						? `${mb((usage.disk_total_mb ?? 0) - (usage.disk_free_mb ?? 0))} of ${mb(usage.disk_total_mb)}`
						: 'Not known'}
				</td>
				<td data-label="System">{n.info?.os ?? 'Not known'}</td>
			{/snippet}
		</Table>
		<Pages next={data.next} />
	{:else if page.url.search}
		<EmptyState title="No node like that"><p>Try less of the name, or another owner.</p></EmptyState>
	{:else}
		<EmptyState title="No node yet"><p>Nodes that people add show up here.</p></EmptyState>
	{/if}
	<p class="muted">Files and consoles stay with the owners of the machines, also for administrators.</p>
</div>

<style>
	.list {
		display: grid;
		gap: 1rem;
	}
	.named {
		--size: 2rem;
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.named div {
		min-width: 9rem;
		max-width: 16rem;
	}
	strong {
		display: block;
		overflow: hidden;
		font-weight: 500;
		text-overflow: ellipsis;
	}
	p {
		font-size: var(--small);
	}
	/* One line for each, however many there are; what does not fit is scrolled to. */
	@media (min-width: 48rem) {
		.list :global(td) {
			white-space: nowrap;
		}
	}
</style>
