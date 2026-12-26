<script lang="ts">
	import { formatCount, formatDate, newestFirst, shorten, TYPES, type ProjectType } from '#lib/content.ts';
	import { play } from '#lib/motion.ts';
	import { categoryName } from '#lib/tags.ts';
	import type { Listed } from '#lib/server/projects.ts';
	import Icon from './Icon.svelte';
	import Loaders from './Loaders.svelte';
	import Band from './Band.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	// `query` keeps the chosen version and loader on the way to a download.
	// `cards` sets them side by side, each under a band of its own icon.
	let { items, query = '', cards = false }: { items: Listed[]; query?: string; cards?: boolean } = $props();

	// When a filter changes the list, projects that stay move to their new place and new ones fade in.
	let list = $state<HTMLElement>();
	let before: Map<string | undefined, [number, number]> | undefined;
	const rows = () => [...(list?.children ?? [])] as HTMLElement[];
	$effect.pre(() => {
		if (items && list)
			before = new Map(rows().map((row) => [row.dataset.id, [row.offsetLeft, row.offsetTop]]));
	});
	$effect(() => {
		if (!items || !before) return;
		for (const row of rows()) {
			const from = before.get(row.dataset.id);
			if (from === undefined) play(row, { opacity: [0, 1] });
			else {
				const [x, y] = [from[0] - row.offsetLeft, from[1] - row.offsetTop];
				if (x || y) play(row, { transform: [`translate(${x}px, ${y}px)`, 'translate(0px, 0px)'] }, 'soft');
			}
		}
		before = undefined;
	});
</script>

<ul bind:this={list} class={{ cards }}>
	{#each items as item (item.id)}
		<li data-id={item.id}>
			{#if cards}<Band picture={item.picture} />{/if}
			<ProjectIcon icon={item.picture} type={item.type as ProjectType} />
			<div class="what">
				<h3><a href="/projects/{item.slug}{query}">{item.title}</a></h3>
				<p>{item.summary}</p>
			</div>
			<dl>
				<div class="count">
					<dt><Icon name="download" /><span class="visually-hidden">Downloads</span></dt>
					<dd>{formatCount(item.downloads)}</dd>
				</div>
				<div>
					<dt class="visually-hidden">Type</dt>
					<dd>{TYPES[item.type as ProjectType]?.one ?? item.type}</dd>
				</div>
				{#if item.loaders.length}
					<div class="loaders">
						<dt class="visually-hidden">Loaders</dt>
						<dd><Loaders ids={item.loaders} keep={2} /></dd>
					</div>
				{/if}
				<div class="versions">
					<dt class="visually-hidden">Minecraft versions</dt>
					<dd>{shorten(newestFirst(item.game_versions), 2)}</dd>
				</div>
				{#if item.categories.length}
					<div class="categories">
						<dt><Icon name="tag" /><span class="visually-hidden">Categories</span></dt>
						<dd>{shorten(item.categories.map(categoryName), 3)}</dd>
					</div>
				{/if}
				<div>
					<dt class="visually-hidden">Updated</dt>
					<dd><time datetime={item.updated_at}>{formatDate(item.updated_at)}</time></dd>
				</div>
			</dl>
		</li>
	{/each}
</ul>

<style>
	ul {
		container-type: inline-size;
		padding: 0;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
	}
	li {
		--size: 3.75rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: start;
		gap: 0.6rem 1.1rem;
		padding: 1.1rem 1.25rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li:hover {
		background: var(--hover);
	}
	h3 {
		font-size: 1.125rem;
		font-weight: 500;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	/* The whole row is the link. */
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
	a:focus-visible::after {
		border-radius: var(--radius-lg);
		outline: var(--focus);
		outline-offset: -3px;
	}
	p {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		margin-top: 0.15rem;
		color: var(--ink-2);
		overflow-wrap: anywhere;
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		grid-column: 2;
		gap: 0.25rem 1rem;
		color: var(--ink-2);
		font-size: var(--small);
	}
	dl :is(.count, .categories) {
		display: flex;
		align-items: center;
		gap: 0.35rem;
	}
	dl .count {
		color: var(--ink);
		font-weight: 500;
		font-variant-numeric: tabular-nums;
	}
	:is(.count, .categories) dt {
		display: flex;
	}
	.loaders {
		padding: 0.05rem 0.6rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
		color: var(--ink);
	}
	@container (min-width: 44rem) {
		ul:not(.cards) dl div:last-child {
			margin-inline-start: auto;
		}
	}
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(18.5rem, 100%), 1fr));
		gap: 1rem;
		overflow: visible;
		border: 0;
		border-radius: 0;
		background: none;
	}
	.cards li {
		--size: 4.5rem;
		--band: 5rem;
		grid-template-rows: auto auto 1fr;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.75rem;
		padding: 0 1.1rem 1rem;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
		transition: border-color 0.15s;
	}
	.cards li:hover {
		border-color: var(--line-strong);
	}
	.cards li > :global(.project-icon) {
		position: relative;
		margin-top: calc(var(--band) - 2.5rem);
		border: 0;
		border-radius: 0.8rem;
		outline: 4px solid var(--surface);
	}
	.cards dl {
		align-self: end;
		grid-column: 1;
		gap: 0.2rem 0.9rem;
	}
	/* What decides whether it can be used at all comes first, then how it is doing. */
	.cards .loaders {
		order: -3;
	}
	.cards .versions {
		order: -2;
	}
	.cards .categories {
		flex-basis: 100%;
		order: -1;
	}
	/* The end of the first line. */
	.cards dl::before {
		content: '';
		flex-basis: 100%;
		order: -1;
	}
	.cards dl div:last-child {
		margin-inline-start: auto;
	}
</style>
