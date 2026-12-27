<script lang="ts">
	import { formatCount, TYPES } from '#lib/content.ts';
	import { settle } from '#lib/motion.ts';
	import type { Listed } from '#lib/server/projects.ts';
	import Icon from './Icon.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	// Projects by number of downloads. `from` is the place of the first one, `wide` adds what it does.
	type Props = { items: Listed[]; from?: number; week?: boolean; wide?: boolean };
	let { items, from = 1, week = false, wide = false }: Props = $props();
	let most = $derived(Math.max(1, ...items.map((i) => i.downloads)));
</script>

<ol start={from} class={{ wide }} {@attach settle}>
	{#each items as item, i (item.id)}
		<li class={{ first: from + i === 1 }}>
			<span class="place">{from + i}</span>
			<ProjectIcon icon={item.picture} type={item.type} />
			<div>
				<h3><a href="/projects/{item.slug}">{item.title}</a></h3>
				<p>{wide ? item.summary : TYPES[item.type]?.one}</p>
			</div>
			<p class="count">
				<Icon name="download" />{formatCount(item.downloads)}
				<span class="visually-hidden">downloads{week ? ' this week' : ''}</span>
				<!-- The same number once more, to be seen at a glance. -->
				<svg class="bar" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true">
					<rect width={(item.downloads / most) * 100} height="4" />
				</svg>
			</p>
		</li>
	{/each}
</ol>

<style>
	ol {
		padding: 0.4rem 0;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
	}
	li {
		--size: 2.75rem;
		position: relative;
		display: grid;
		grid-template-columns: 1.9rem auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.15rem 0.9rem;
		padding: 0.6rem 1.1rem;
	}
	li:hover {
		background: var(--hover);
	}
	.place {
		color: var(--ink-2);
		font-size: 1.25rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		text-align: center;
	}
	.first {
		--size: 4rem;
		padding-block: 0.9rem;
	}
	.first .place {
		color: var(--link);
		font-size: 2rem;
	}
	.first h3 {
		font-size: 1.25rem;
	}
	h3 {
		overflow: hidden;
		font-size: 1.0625rem;
		font-weight: 500;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	a::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	li:hover a {
		color: var(--link);
	}
	a:focus-visible {
		outline: none;
	}
	li:has(a:focus-visible) {
		outline: var(--focus);
		outline-offset: -3px;
	}
	div p {
		overflow: hidden;
		color: var(--ink-2);
		font-size: var(--small);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.count {
		display: flex;
		align-items: center;
		justify-content: end;
		flex-wrap: wrap;
		gap: 0.3rem 0.4rem;
		width: 5.5rem;
		font-weight: 500;
		font-variant-numeric: tabular-nums;
	}
	.count > :global(svg:first-child) {
		color: var(--ink-2);
	}
	.bar {
		width: 100%;
		height: 4px;
		background: var(--hover);
	}
	.bar rect {
		fill: var(--accent);
	}
	@media (max-width: 30rem) {
		li {
			grid-template-columns: 1.5rem auto minmax(0, 1fr) auto;
			column-gap: 0.7rem;
			padding-inline: 0.8rem;
		}
		.first {
			--size: 3.25rem;
		}
		.first .place {
			font-size: 1.5rem;
		}
		/* Room for the name. */
		h3 {
			white-space: normal;
		}
		.count {
			width: 4.25rem;
		}
	}
</style>
