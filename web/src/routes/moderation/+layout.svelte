<script lang="ts">
	import Tabs from '#lib/components/Tabs.svelte';

	let { children } = $props();
</script>

<div class="stack">
	<h1>Moderation</h1>
	<Tabs
		label="Moderation"
		tabs={[
			['/moderation', 'Queue'],
			['/moderation/reports', 'Reports'],
			['/moderation/appeals', 'Appeals']
		]}
	/>
	{@render children()}
</div>
