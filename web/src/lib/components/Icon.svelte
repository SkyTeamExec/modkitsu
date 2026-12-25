<script lang="ts" module>
	// Drawn for ModKitsu on a 16-unit grid with square joins, like the blocks they stand for.
	const icons = {
		home: 'M2 7 8 2l6 5v7H2ZM6.5 14v-4h3v4',
		search: 'M7 2.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9ZM10.3 10.3 14 14',
		mod: 'M2.5 5.5H6V4a2 2 0 0 1 4 0v1.5h3.5V9H12a2 2 0 0 0 0 4h1.5v.5h-11Z',
		plugin: 'M5 2v4M11 2v4M3 6h10v3l-3 3H6L3 9ZM8 12v2.5',
		modpack: 'M8 1.8 14 5v6L8 14.2 2 11V5ZM2 5l6 3.2L14 5M8 8.2v6',
		resourcepack: 'M2.5 2.5h11v11h-11ZM2.5 11l3.5-4 3 3 2-2 2.5 2.5M10 5.5h1',
		datapack: 'M2.5 2.5h11v3.7h-11ZM2.5 6.2h11v3.6h-11ZM2.5 9.8h11v3.7h-11ZM4.7 4.4h1M4.7 8h1M4.7 11.6h1',
		menu: 'M2 4h12M2 8h12M2 12h12',
		close: 'M3.5 3.5l9 9M12.5 3.5l-9 9',
		download: 'M8 2v8M4.5 6.5 8 10l3.5-3.5M2.5 13.5h11',
		dashboard: 'M2 3.5h5l1.5 2H14v8H2ZM8 7.5v4M6 9.5h4',
		settings: 'M2 4.5h6M12 4.5h2M2 11.5h2M8 11.5h6M8 2.5h4v4H8ZM4 9.5h4v4H4Z',
		moderation: 'M8 1.8 13.5 4v4.5L8 14.2 2.5 8.5V4ZM5.5 7.5l2 2 3-3.5',
		revenue: 'M2 3.5h12v9H2ZM8 6a2 2 0 1 0 0 4 2 2 0 0 0 0-4ZM4 8h.5M11.5 8h.5',
		copy: 'M5.5 5.5h8v8h-8ZM3.5 10.5h-1v-8h8v1'
	};
	export type IconName = keyof typeof icons;
</script>

<script lang="ts">
	let { name }: { name: IconName } = $props();
</script>

<svg viewBox="0 0 16 16" aria-hidden="true"><path d={icons[name]} /></svg>

<style>
	svg {
		width: 1em;
		height: 1em;
		flex: none;
		fill: none;
		stroke: currentColor;
		stroke-width: 1.4;
	}
</style>
