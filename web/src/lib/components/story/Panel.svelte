<script lang="ts" module>
	/** The panel opens, the server says what it does, then the players find their way to it. */
	export function run(timeline: gsap.core.Timeline) {
		timeline
			.from('.window', { y: 20, opacity: 0, duration: 0.8 })
			.from('.line', { opacity: 0, duration: 0.3, stagger: 0.3 })
			.from('.wire', { opacity: 0, duration: 0.5 })
			.from('.player', { x: (i) => (i ? 24 : -24), opacity: 0, duration: 0.8, stagger: 0.3 })
			.to({}, { duration: 0.4 });
	}
</script>

<script lang="ts">
	import { point } from '#lib/iso.ts';
	import Box from './Box.svelte';
	import Figure from './Figure.svelte';
	// What a server writes, as its console shows it.
	const lines = [
		'Starting Minecraft server',
		'Preparing level "world"',
		'Done! For help, type "help"',
		'Alex joined the game'
	];
</script>

<svg viewBox="-112 -80 224 200" aria-hidden="true">
	<g class="window">
		<rect class="frame" x="-104" y="-76" width="208" height="122" rx="8" />
		<circle cx="-93" cy="-65" r="3" fill="var(--ok)" />
		<text x="-86" y="-62.5" class="name">survival</text>
		<rect class="key" x="36" y="-71" width="34" height="12" rx="4" />
		<text x="53" y="-62.8" text-anchor="middle">Restart</text>
		<rect class="key" x="74" y="-71" width="24" height="12" rx="4" />
		<text x="86" y="-62.8" text-anchor="middle">Stop</text>
		<rect x="-98" y="-53" width="36" height="12" rx="4" fill="var(--accent)" />
		<text x="-80" y="-44.8" text-anchor="middle" class="on">Console</text>
		<text x="-44" y="-44.8" text-anchor="middle">Files</text>
		<text x="-12" y="-44.8" text-anchor="middle">Mods</text>
		<text x="30" y="-44.8" text-anchor="middle">Snapshots</text>
		<rect x="-98" y="-36" width="196" height="76" rx="5" fill="#101c24" />
		<g class="log">
			{#each lines as line, i (line)}
				<text class="line" x="-91" y={-24 + i * 12}>[Server] {line}</text>
			{/each}
			<text class="line typed" x="-91" y="30">&gt; say Welcome, Alex!</text>
		</g>
	</g>
	<!-- Dashed: from the panel to the machine, and from the players to it. -->
	<path class="wire" d="M0 46V68M-62 92L-30 84M62 92L30 84" />
	<g transform="translate(0 84)">
		<Box x={-1} y={-1} z={-0.5} w={2} d={2} h={0.5} tone="steel" />
		{#each [-0.5, 0] as x (x)}
			<path stroke="#9be0ae" stroke-width="3" d="M{point(x, 1, -0.14)}v5" />
		{/each}
	</g>
	<g transform="translate(-76 104)"><g class="player"><Figure kind="rabbit" /></g></g>
	<g transform="translate(76 104)"><g class="player"><Figure kind="badger" /></g></g>
</svg>

<style>
	.frame {
		fill: var(--surface);
		stroke: var(--line-strong);
	}
	.key {
		fill: none;
		stroke: var(--line-strong);
	}
	text {
		fill: var(--ink);
		font-size: 7px;
		font-weight: 500;
	}
	.name {
		font-size: 8.5px;
		font-weight: 700;
	}
	.on {
		fill: var(--on-accent);
	}
	.log text {
		fill: #d6e4ea;
		font-family: ui-monospace, monospace;
		font-weight: 400;
	}
	.log .typed {
		fill: #ffd28a;
	}
	.wire {
		fill: none;
		stroke: var(--ink-2);
		stroke-width: 1.5;
		stroke-dasharray: 3 3;
	}
</style>
