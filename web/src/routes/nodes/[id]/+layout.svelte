<script lang="ts">
	import Flag from '#lib/components/Flag.svelte';
	import Head from '#lib/components/Head.svelte';
	import HostHead from '#lib/components/HostHead.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { now } from '#lib/beats.svelte.ts';
	import { size, watch, whereabouts } from '#lib/fleet.ts';

	let { data, children } = $props();
	let n = $derived(now(data.node));
</script>

<Head title={n.name} />

<div class="stack" {@attach watch(10)}>
	<HostHead
		id={n.id}
		name={n.name}
		status={n.online ? 'online' : 'offline'}
		back="/nodes"
		tabs={[
			[`/nodes/${n.id}`, 'Overview'],
			[`/nodes/${n.id}/people`, 'People'],
			[`/nodes/${n.id}/settings`, 'Settings']
		]}
	>
		{#snippet facts()}
			{#if n.country}<span><Flag code={n.country} />{whereabouts(n.country)}</span>{/if}
			{#if n.info?.os}<span>{n.info.os}</span>{/if}
			<span>{n.info?.cpus ?? 0} CPUs</span>
			<span>{size((n.info?.memory_mb ?? 0) * 2 ** 20)} memory</span>
			{#if n.maintenance}<span>In maintenance</span>{/if}
		{/snippet}
		{#snippet actions()}
			{#if n.online && !n.maintenance}
				<a class="button primary" href="/servers/new"><Icon name="plus" />New server</a>
			{/if}
		{/snippet}
	</HostHead>
	{@render children()}
</div>
