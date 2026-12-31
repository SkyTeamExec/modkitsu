<script lang="ts">
	import Tabs from '#lib/components/Tabs.svelte';
	let { children } = $props();
</script>

<div class="stack">
	<h1>Library</h1>
	<Tabs
		label="Library"
		tabs={[
			['/library', 'Following'],
			['/library/collections', 'Collections'],
			['/library/logs', 'Shared logs']
		]}
	/>
	{@render children()}
</div>
