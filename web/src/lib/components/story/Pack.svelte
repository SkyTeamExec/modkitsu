<script lang="ts" module>
	/** The mods are listed one by one; then the pack is handed to everybody who plays. */
	export function pack(timeline: gsap.core.Timeline) {
		timeline
			.from('.mod', { opacity: 0, x: -32, duration: 0.6, stagger: 0.35 })
			.from('.same', { opacity: 0, y: 12, duration: 0.5 })
			.to({}, { duration: 0.4 });
	}
</script>

<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import type { Tone } from '#lib/iso.ts';
	import { TONES } from '#lib/iso.ts';
	// What is inside a modpack, as a list: kinds of mods, not the names of any that exist.
	const mods: [name: string, tone: Tone][] = [
		['Faster drawing', 'slate'],
		['A map in the corner', 'ochre'],
		['New places to find', 'moss'],
		['More to craft', 'plum']
	];
</script>

<div class="pack" aria-hidden="true">
	<div class="of">
		<Icon name="modpack" />
		<strong>Your modpack</strong>
		<span>1.21.4</span>
		<span>Fabric</span>
	</div>
	<ul>
		{#each mods as [name, tone] (name)}
			<li class="mod">
				<i style:--top={TONES[tone][0]} style:--left={TONES[tone][1]}></i>
				{name}
				<span><Icon name="check" />Exact file</span>
			</li>
		{/each}
	</ul>
	<p class="same"><Icon name="people" />Everybody plays with the same files</p>
</div>

<style>
	.pack {
		width: min(100%, 26rem);
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1rem;
		background: var(--panel);
		box-shadow: var(--shadow);
		font-size: var(--small);
		text-align: start;
	}
	/* Stronger than what a scene says of the drawing it shows. */
	.pack :is(div, li span, p) > :global(svg) {
		flex: none;
		width: 1.1rem;
		height: 1.1rem;
	}
	.of,
	li,
	.same {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.85rem 1rem;
	}
	.of {
		flex-wrap: wrap;
		border-bottom: 3px solid var(--strap);
	}
	.of strong {
		flex: 1;
		font-size: 1rem;
	}
	.of span {
		padding: 0.15rem 0.6rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		border-bottom: 1px solid var(--line);
	}
	/* A block of the mod, its top lit. */
	i {
		flex: none;
		width: 1.75rem;
		height: 1.75rem;
		border-radius: 0.4rem;
		background: linear-gradient(var(--top) 40%, var(--left) 0);
	}
	li span {
		display: flex;
		align-items: center;
		gap: 0.3rem;
		margin-inline-start: auto;
		color: var(--ink-2);
		white-space: nowrap;
	}
	.same {
		justify-content: center;
		margin: 0;
		background: var(--ground);
		color: var(--ink);
	}
</style>
