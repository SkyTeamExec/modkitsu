<script lang="ts">
	import type { Snippet } from 'svelte';
	import Tabs from './Tabs.svelte';
	// Servers and the nodes they run on are two lists of one place.
	let { title, lead, children }: { title: string; lead: string; children?: Snippet } = $props();
</script>

<header>
	<div class="row">
		<div>
			<h1>{title}</h1>
			<p class="muted">{lead}</p>
		</div>
		{@render children?.()}
	</div>
	<Tabs
		label="Hosting"
		tabs={[
			['/servers', 'Servers'],
			['/nodes', 'Nodes']
		]}
	/>
</header>

<style>
	header {
		display: grid;
		gap: 1rem;
	}
	.row {
		justify-content: space-between;
	}
</style>
