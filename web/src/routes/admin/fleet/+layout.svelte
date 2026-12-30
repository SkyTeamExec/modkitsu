<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Tabs from '#lib/components/Tabs.svelte';

	let { children } = $props();
</script>

<Head title="Server platform" />

<div class="stack">
	<h1>Server platform</h1>
	<Tabs
		label="Server platform"
		tabs={[
			['/admin/fleet', 'Overview'],
			['/admin/fleet/nodes', 'Nodes'],
			['/admin/fleet/servers', 'Servers'],
			['/admin/fleet/plans', 'Plans'],
			['/admin/fleet/relays', 'Relays']
		]}
	/>
	{@render children()}
</div>
