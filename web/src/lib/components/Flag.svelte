<script lang="ts" module>
	// Windows has no letters for flags, so they are pictures. Each is fetched only where it is shown.
	const files = import.meta.glob<string>('#flags/??.svg', { eager: true, query: '?url', import: 'default' });
	const flags = Object.fromEntries(Object.entries(files).map(([path, url]) => [path.slice(-6, -4), url]));
</script>

<script lang="ts">
	// Two letters of a country. Its name stands beside it.
	let { code }: { code: string } = $props();
	let src = $derived(flags[code]);
</script>

{#if src}<img {src} alt="" width="21" height="14" decoding="async" />{/if}

<style>
	img {
		flex: none;
		width: 1.3125rem;
		height: 0.875rem;
		border-radius: 0.2rem;
		box-shadow: 0 0 0 1px var(--line);
	}
</style>
