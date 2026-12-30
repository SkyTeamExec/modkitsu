<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import HostIcon from '#lib/components/HostIcon.svelte';
	import Status from '#lib/components/Status.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { size, software } from '#lib/fleet.ts';

	let { data } = $props();
	const mb = (n: number | undefined) => size((n ?? 0) * 2 ** 20);
	// Nodes report every few seconds.
	const online = (seen: string | null) => !!seen && Date.now() - Date.parse(seen) < 90_000;
</script>

{#snippet owner(id: string)}
	{const name = $derived(data.names[id])}
	{#if name}<a href="/users/{name}">{name}</a>{:else}Unknown{/if}
{/snippet}

<p class="muted">
	What runs is on the machines of its owners. Their files and consoles are not open to administrators.
</p>

<section class="stack" aria-labelledby="nodes">
	<h2 id="nodes">Nodes</h2>
	{#if data.nodes.length}
		<Table
			caption="Nodes"
			columns={['Name', 'Owner', 'System', 'Processor', 'Memory', 'Servers', 'Seen']}
			items={data.nodes}
		>
			{#snippet row(n)}
				<td><span class="named"><HostIcon />{n.name}</span></td>
				<td data-label="Owner">{@render owner(n.owner_id)}</td>
				<td data-label="System">{n.info?.os ?? 'Not known'}</td>
				<td data-label="Processor">{Math.round(n.usage?.cpu_percent ?? 0)}% of {n.info?.cpus ?? 0} CPUs</td>
				<td data-label="Memory">{mb(n.usage?.memory_used_mb)} of {mb(n.info?.memory_mb)}</td>
				<td data-label="Servers">{n.servers}</td>
				<td data-label="Seen">
					{#if online(n.last_seen_at)}<Status status="online" />{:else}{n.last_seen_at
							? formatAgo(n.last_seen_at)
							: 'Never'}{/if}
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="No node yet"><p>Nodes that people add show up here.</p></EmptyState>
	{/if}
</section>

<section class="stack" aria-labelledby="servers">
	<h2 id="servers">Servers</h2>
	{#if data.servers.length}
		<Table
			caption="Servers"
			columns={['Name', 'Owner', 'Software', 'Memory', 'Way in', 'Made on', 'Status']}
			items={data.servers}
		>
			{#snippet row(s)}
				<td><span class="named"><HostIcon loader={s.loader} />{s.name}</span></td>
				<td data-label="Owner">{@render owner(s.owner_id)}</td>
				<td data-label="Software">{software(s)}</td>
				<td data-label="Memory">{mb(s.memory_mb)}</td>
				<td data-label="Way in">{s.relay ? 'Relay' : 'Open port'}</td>
				<td data-label="Made on">{formatDate(s.created_at)}</td>
				<td data-label="Status"><Status status={s.status} /></td>
			{/snippet}
		</Table>
		{#if data.next}<div class="row"><a class="button" href="?cursor={data.next}">Older servers</a></div>{/if}
	{:else}
		<EmptyState title="No server yet"><p>Servers that people make show up here.</p></EmptyState>
	{/if}
</section>

<style>
	h2 {
		font-size: 1.125rem;
	}
	section {
		gap: 0.75rem;
	}
	.named {
		--size: 2rem;
		display: inline-flex;
		align-items: center;
		gap: 0.6rem;
		font-weight: 500;
	}
</style>
