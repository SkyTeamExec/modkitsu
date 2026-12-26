<script lang="ts">
	import {
		formatCount,
		formatDate,
		loaderName,
		newestFirst,
		shorten,
		TYPES,
		type ProjectType
	} from '#lib/content.ts';
	import { play } from '#lib/motion.ts';
	import type { Listed } from '#lib/server/projects.ts';
	import Icon from './Icon.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	// `query` keeps the chosen version and loader on the way to a download.
	// `cards` sets them side by side instead of in rows.
	let { items, query = '', cards = false }: { items: Listed[]; query?: string; cards?: boolean } = $props();

	// When a filter changes the list, projects that stay move to their new place and new ones fade in.
	let list = $state<HTMLElement>();
	let before: Map<string | undefined, number> | undefined;
	const rows = () => [...(list?.children ?? [])] as HTMLElement[];
	$effect.pre(() => {
		if (items && list) before = new Map(rows().map((row) => [row.dataset.id, row.offsetTop]));
	});
	$effect(() => {
		if (!items || !before) return;
		for (const row of rows()) {
			const from = before.get(row.dataset.id);
			if (from === undefined) play(row, { opacity: [0, 1] });
			else if (from !== row.offsetTop)
				play(row, { transform: [`translateY(${from - row.offsetTop}px)`, 'translateY(0px)'] }, 'soft');
		}
		before = undefined;
	});
</script>

<ul bind:this={list} class={{ cards }}>
	{#each items as item (item.id)}
		<li data-id={item.id}>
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
				<div class="loaders">
					<dt class="visually-hidden">Loaders</dt>
					<dd>{shorten(item.loaders.map(loaderName), 2)}</dd>
				</div>
				<div>
					<dt class="visually-hidden">Minecraft versions</dt>
					<dd>{shorten(newestFirst(item.game_versions), 2)}</dd>
				</div>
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
		background: var(--surface);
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
	dl .count {
		display: flex;
		align-items: center;
		gap: 0.35rem;
		color: var(--ink);
		font-weight: 500;
		font-variant-numeric: tabular-nums;
	}
	.count dt {
		display: flex;
	}
	.loaders {
		padding: 0.05rem 0.6rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
		color: var(--ink);
	}
	.loaders:not(:has(dd:not(:empty))) {
		display: none;
	}
	@container (min-width: 44rem) {
		ul:not(.cards) dl div:last-child {
			margin-inline-start: auto;
		}
	}
	.cards {
		display: grid;
		gap: 1px;
		background: var(--line);
	}
	.cards li {
		border: 0;
		background: var(--surface);
	}
	.cards li:hover {
		background: var(--hover);
	}
	@media (min-width: 60rem) {
		.cards {
			grid-template-columns: 1fr 1fr;
		}
		/* An odd one out would leave a hole. */
		.cards li:last-child:nth-child(odd) {
			grid-column: 1 / -1;
		}
	}
</style>
