<script lang="ts" module>
	// Drawn for ModKitsu on a 16-unit grid with square joins, like the blocks they stand for.
	const icons = {
		client: 'M2 2.5h12v8.5H2ZM5.5 13.5h5M8 11v2.5',
		server: 'M2.5 2.5h11V7h-11ZM2.5 9h11v4.5h-11ZM4.7 4.75h1M4.7 11.25h1M8.5 4.75h2.8M8.5 11.25h2.8',
		both: 'M1.5 3.5h8v6h-8ZM3.5 12h4M5.5 9.5V12M11.5 3.5h3V12h-3ZM12.7 5.7h.6',
		flower: 'M6.5 2h3v4.5H14v3H9.5V14h-3V9.5H2v-3h4.5ZM8 7.8v.4',
		lantern: 'M8 1.5v2M5.5 3.5h5M5.5 11.5h5M8 11.5v3M5.5 3.5 3 6v3l2.5 2.5M10.5 3.5 13 6v3l-2.5 2.5M8 3.5v8',
		firework:
			'M8 1.5v4M8 10.5v4M1.5 8h4M10.5 8h4M3.4 3.4l2.3 2.3M10.3 10.3l2.3 2.3M12.6 3.4l-2.3 2.3M5.7 10.3l-2.3 2.3',
		crescent:
			'M7 2.5C3.500 3 1.500 5.500 2 8.500s3 5 6.500 5c2 0 3.500-1 4.500-2.500-4 .500-7.500-2-6-8.500ZM11.500 3.500v3M10 5h3',
		cut: 'M4 2.5l6.300 8M12 2.5l-6.300 8M4.500 10.200h1.600v3.300H2.500v-3.300ZM9.900 10.200h3.600v3.300H9.900Z',
		paste: 'M5 3.500H2.500v10h11v-10H11M5 2h6v3H5ZM5.500 8h5M5.500 10.800h5',
		pickaxe: 'M2.500 5.500C5 2 11 2 13.500 5.500M8 3.500v11',
		cake: 'M2.500 13.500v-5h11v5ZM2.500 11h11M8 8.500v-3M8 2.500v1',
		pumpkin: 'M8 4.5v-2l2-1M5 4.5h6L13.5 7v4L11 13.5H5L2.5 11V7ZM5.5 8h1M9.5 8h1M5.5 11h5',
		leaf: 'M13.5 2.5v5l-5 5h-5v-5l5-5ZM2 14l7-7',
		snow: 'M8 1.5v13M1.5 8h13M3.5 3.5l9 9M12.5 3.5l-9 9M6 2.5l2 2 2-2M6 13.5l2-2 2 2',
		tag: 'M2.5 2.5H8L13.5 8 8 13.5 2.5 8ZM5 5.3h.7',
		organization: 'M2.5 13.5v-11h6v11ZM8.5 6.5h5v7h-5M5 5.3h1M5 8h1M5 10.7h1M10.7 9h.7M10.7 11.2h.7',
		info: 'M2.5 2.5h11v11h-11ZM8 7.3V11M8 4.6v.8',
		home: 'M2 7 8 2l6 5v7H2ZM6.5 14v-4h3v4',
		search: 'M7 2.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9ZM10.3 10.3 14 14',
		compass: 'M8 2a6 6 0 1 0 0 12A6 6 0 0 0 8 2ZM11 5 9.2 9.2 5 11 6.800 6.800Z',
		grid: 'M2.5 2.5h4.300v4.300H2.500ZM9.200 2.500h4.300v4.300H9.200ZM2.500 9.200h4.300v4.300H2.500ZM9.200 9.200h4.300v4.300H9.200Z',
		list: 'M2.5 3h2v2h-2ZM7 4h7M2.5 7h2v2h-2ZM7 8h7M2.5 11h2v2h-2ZM7 12h7',
		mod: 'M2.5 5.5H6V4a2 2 0 0 1 4 0v1.5h3.5V9H12a2 2 0 0 0 0 4h1.5v.5h-11Z',
		plugin: 'M5 2v4M11 2v4M3 6h10v3l-3 3H6L3 9ZM8 12v2.5',
		modpack: 'M8 1.8 14 5v6L8 14.2 2 11V5ZM2 5l6 3.2L14 5M8 8.2v6',
		resourcepack: 'M2.5 2.5h11v11h-11ZM2.5 11l3.5-4 3 3 2-2 2.5 2.5M10 5.5h1',
		shader: 'M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11M8 2.5v11M10.5 5h1.8M10.5 8h3M10.5 11h1.8',
		ban: 'M8 2.5a5.5 5.5 0 1 0 0 11a5.5 5.5 0 1 0 0-11M4.2 4.2l7.6 7.6',
		datapack: 'M2.5 2.5h11v3.7h-11ZM2.5 6.2h11v3.6h-11ZM2.5 9.8h11v3.7h-11ZM4.7 4.4h1M4.7 8h1M4.7 11.6h1',
		sun: 'M5.5 5.5h5v5h-5ZM8 1.5v2M8 12.5v2M1.5 8h2M12.5 8h2M3.4 3.4l1.3 1.3M11.3 11.3l1.3 1.3M12.6 3.4l-1.3 1.3M4.7 11.3l-1.3 1.3',
		moon: 'M6 2.5H4v2H2.5v7H4v2h7.5V12h2V9.5H9v-2H7v-3H6Z',
		sidebar: 'M2 2.5h12v11H2ZM6.5 2.5v11M4 5.2h.6M4 8h.6',
		menu: 'M2 4h12M2 8h12M2 12h12',
		close: 'M3.5 3.5l9 9M12.5 3.5l-9 9',
		download: 'M8 2v8M4.5 6.5 8 10l3.5-3.5M2.5 13.5h11',
		dashboard: 'M2 3.5h5l1.5 2H14v8H2ZM8 7.5v4M6 9.5h4',
		settings: 'M2 4.5h6M12 4.5h2M2 11.5h2M8 11.5h6M8 2.5h4v4H8ZM4 9.5h4v4H4Z',
		moderation: 'M8 1.8 13.5 4v4.5L8 14.2 2.5 8.5V4ZM5.5 7.5l2 2 3-3.5',
		revenue: 'M2 3.5h12v9H2ZM8 6a2 2 0 1 0 0 4 2 2 0 0 0 0-4ZM4 8h.5M11.5 8h.5',
		copy: 'M5.5 5.5h8v8h-8ZM3.5 10.5h-1v-8h8v1',
		charts: 'M2.5 13.5v-5h3v5ZM6.5 13.5v-11h3v11ZM10.5 13.5v-7h3v7Z',
		bookmark: 'M4 2h8v12l-4-3-4 3Z',
		heart: 'M8 13.7 2 7.8V4.6L4.1 2.5h2L8 4.4l1.9-1.9h2L14 4.6v3.2Z',
		history: 'M2.5 2.5v3.7h3.7M2.6 6a5.7 5.7 0 1 1-.2 3M8 5v3.3l2.4 1.4',
		library: 'M2.5 2.5h3v11h-3ZM5.5 4.5h3v9h-3ZM9.5 3.7l2.7-.8 2.6 10-2.7.7Z',
		globe: 'M8 2a6 6 0 1 0 0 12A6 6 0 0 0 8 2ZM2 8h12M8 2c-3.4 3.6-3.4 8.4 0 12M8 2c3.4 3.6 3.4 8.4 0 12',
		lock: 'M3 7h10v6.5H3ZM5.3 7V4.7a2.7 2.7 0 0 1 5.4 0V7M8 9.5v1.7',
		edit: 'M2.5 13.5v-3l8-8 3 3-8 8ZM8.7 4.3l3 3',
		inbox: 'M2.5 3h11v10h-11ZM2.5 9H6l1 2h2l1-2h3.5',
		people:
			'M6 3a2 2 0 1 0 0 4 2 2 0 0 0 0-4ZM2 13v-2.5L4 9h4l2 1.5V13M10.5 3.3a2 2 0 0 1 0 3.6M12 9.3l2 1.2V13',
		person: 'M8 2.5a2.75 2.75 0 1 0 0 5.5 2.75 2.75 0 0 0 0-5.5ZM2.5 14v-2L5 10h6l2.5 2v2',
		more: 'M2.5 7.3h1.4v1.4H2.5ZM7.3 7.3h1.4v1.4H7.3ZM12.1 7.3h1.4v1.4h-1.4Z',
		flag: 'M3.5 14V2.5h9L10.5 6l2 3.5h-9',
		link: 'M6.5 9.5l3-3M7 4.5 9 2.5h2l2.5 2.5v2l-2 2M9 11.5l-2 2H5L2.5 11V9l2-2',
		open: 'M6 3H3v10h10v-3M9 2.5h4.5V7M13.5 2.5 7.5 8.5',
		check: 'M3 8.5l3.5 3.5L13 4.5',
		back: 'M10 3.5 5.5 8l4.5 4.5',
		down: 'M3.5 6 8 10.5 12.5 6',
		left: 'M10 3.5 5.5 8l4.5 4.5',
		right: 'M6 3.5 10.5 8 6 12.5',
		play: 'M4.5 2.5v11L13 8Z',
		stop: 'M3.5 3.5h9v9h-9Z',
		folder: 'M2 3.5h5l1.5 2H14v8H2Z',
		plus: 'M8 3v10M3 8h10',
		minus: 'M3 8h10',
		upload: 'M8 10V2M4.5 5.5 8 2l3.5 3.5M2.5 13.5h11',
		warning: 'M8 2 14.5 13.5h-13ZM8 6.3v3.5M8 11.2v.8',
		trash: 'M2.5 4.5h11M6 4.5v-2h4v2M4 4.5v9h8v-9M6.7 7v4M9.3 7v4',
		leave: 'M7 2.5H2.5v11H7M6 8h7.5M10.5 5l3 3-3 3',
		help: 'M8 1.8 14 5v6l-6 3.2L2 11V5ZM6 6.3V5h4v2.2L8 8.3v.9M8 10.6v1',
		code: 'M5.5 4 1.8 8l3.7 4M10.5 4l3.7 4-3.7 4M9 3 7 13',
		calendar: 'M2.5 3.5h11v10h-11ZM2.5 6.5h11M5.5 2v3M10.5 2v3',
		fox: 'M2.5 2.5 6 5.5h4l3.5-3V9L8 13.5 2.5 9ZM5.5 8.5h.5M10 8.5h.5M7.2 11h1.6'
	};
	export type IconName = keyof typeof icons;
</script>

<script lang="ts">
	let { name, filled = false }: { name: IconName; filled?: boolean } = $props();
</script>

<svg viewBox="0 0 16 16" aria-hidden="true" class={{ filled }}><path d={icons[name]} /></svg>

<style>
	svg {
		width: 1em;
		height: 1em;
		flex: none;
		fill: none;
		stroke: currentColor;
		stroke-width: 1.4;
	}
	.filled {
		fill: currentColor;
	}
</style>
