<script lang="ts">
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Finder from '#lib/components/Finder.svelte';
	import HostIcon from '#lib/components/HostIcon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Status from '#lib/components/Status.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate } from '#lib/content.ts';
	import { size, software, STATUS_FILTER } from '#lib/fleet.ts';

	let { data } = $props();
</script>

{#snippet owner(id: string)}
	{const name = $derived(data.names[id])}
	<p class="muted">
		{#if name && name !== id}<a href="/users/{name}">{name}</a>{:else}Owner unknown{/if}
	</p>
{/snippet}

<div class="list">
	<Finder label="Name of a server" owner filters={[STATUS_FILTER]} />
	{#if data.items.length}
		<Table
			caption="Servers"
			columns={['Server', 'Status', 'Software', 'Memory', 'Way in', 'Made on', 'Runs on']}
			items={data.items}
		>
			{#snippet row(s)}
				<td>
					<div class="named">
						<HostIcon loader={s.loader} />
						<div><strong title={s.name}>{s.name}</strong>{@render owner(s.owner_id)}</div>
					</div>
				</td>
				<td data-label="Status"><Status status={s.status} /></td>
				<td data-label="Software">{software(s)}</td>
				<td data-label="Memory">{size(s.memory_mb * 2 ** 20)}</td>
				<td data-label="Way in">{s.relay ? 'Relay' : 'Open port'}</td>
				<td data-label="Made on">{formatDate(s.created_at)}</td>
				<td data-label="Runs on">
					<a href="/admin/fleet/nodes?node_id={s.node_id}">
						Its node<span class="visually-hidden">, for {s.name}</span>
					</a>
				</td>
			{/snippet}
		</Table>
		<Pages next={data.next} />
	{:else if page.url.search}
		<EmptyState title="No server like that">
			<p>Try less of the name, or another owner or status.</p>
		</EmptyState>
	{:else}
		<EmptyState title="No server yet"><p>Servers that people make show up here.</p></EmptyState>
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
