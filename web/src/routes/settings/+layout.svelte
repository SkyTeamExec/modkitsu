<script lang="ts">
	import Tabs from '#lib/components/Tabs.svelte';

	let { children } = $props();
</script>

<div class="stack">
	<h1>Settings</h1>
	<Tabs
		label="Settings"
		tabs={[
			['/settings', 'Account'],
			['/settings/security', 'Security'],
			['/settings/notifications', 'Notifications'],
			['/settings/tokens', 'API tokens']
		]}
	/>
	{@render children()}
</div>
