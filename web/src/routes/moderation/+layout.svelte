<script lang="ts">
	import Tabs from '#lib/components/Tabs.svelte';

	let { data, children } = $props();
</script>

<div class="stack">
	<h1>Moderation</h1>
	<Tabs
		label="Moderation"
		tabs={[
			['/moderation', 'New projects', data.waiting?.projects],
			['/moderation/updates', 'Flagged versions', data.waiting?.versions],
			['/moderation/reports', 'Reports', data.waiting?.reports],
			['/moderation/appeals', 'Appeals', data.waiting?.appeals]
		]}
	/>
	{@render children()}
</div>
