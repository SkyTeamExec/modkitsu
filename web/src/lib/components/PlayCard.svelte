<script lang="ts">
	import { software } from '#lib/fleet.ts';
	import { crowd, place, type Played } from '#lib/play.ts';
	import Flag from './Flag.svelte';
	import Icon from './Icon.svelte';
	import Pill from './Pill.svelte';
	import ServerArt from './ServerArt.svelte';
	// A server among others that people can play on. The whole card opens it.
	type Props = { p: Played; href?: string; site?: string; onclick?: () => void };
	let { p, href, site = '', onclick }: Props = $props();
	const at = (path: string) => path && site + path;
</script>

<li>
	<div class="band"><ServerArt kind="banner" id={p.id} name={p.title} src={at(p.banner)} /></div>
	<div class="icon"><ServerArt kind="icon" id={p.id} name={p.title} src={at(p.icon)} /></div>
	<p class="players">
		<Icon name="people" /><span class="visually-hidden">Players:</span>{crowd(p)}
	</p>
	<h2>
		{#if href}<a {href}>{p.title}</a>{:else}<button type="button" {onclick}>{p.title}</button>{/if}
	</h2>
	<p class="about">{p.description}</p>
	<div class="facts">
		<Pill>{software(p)}</Pill>
		<Pill>{p.online_mode ? 'Microsoft accounts' : 'Any account'}</Pill>
		<Pill><Flag code={p.country} />{place(p)}</Pill>
	</div>
</li>

<style>
	li {
		--band: 7rem;
		--size: 4rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		grid-template-rows: var(--band) auto auto 1fr;
		gap: 0 0.9rem;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
		overflow-wrap: anywhere;
		transition: border-color 0.15s;
	}
	li:hover {
		border-color: var(--line-strong);
	}
	.band {
		grid-column: 1 / -1;
	}
	.icon {
		margin: -1.75rem 0 0 1rem;
		border-radius: calc(var(--size) / 5.5);
		outline: 4px solid var(--surface);
	}
	.icon,
	.players {
		position: relative;
	}
	.players {
		display: inline-flex;
		align-items: center;
		align-self: center;
		justify-self: end;
		gap: 0.4rem;
		margin-right: 1rem;
		color: var(--ink-2);
		font-variant-numeric: tabular-nums;
	}
	h2,
	.about,
	.facts {
		grid-column: 1 / -1;
		margin-inline: 1rem;
	}
	h2 {
		margin-top: 0.6rem;
		font-size: 1.1875rem;
	}
	h2 a,
	h2 button {
		min-height: 0;
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		text-align: start;
		text-decoration: none;
	}
	h2 :is(a, button)::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
	}
	li:hover h2 :is(a, button) {
		color: var(--link);
	}
	.about {
		display: -webkit-box;
		margin-top: 0.25rem;
		overflow: hidden;
		color: var(--ink-2);
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-self: end;
		gap: 0.4rem;
		margin-block: 0.9rem 1rem;
	}
</style>
