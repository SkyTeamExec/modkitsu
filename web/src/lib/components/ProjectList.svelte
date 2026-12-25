<script lang="ts">
	import { formatDate, loaderName, newestFirst, shorten, TYPES, type ProjectType } from '#lib/content.ts';
	import { play } from '#lib/motion.ts';
	import type { Listed } from '#lib/server/projects.ts';
	import ProjectIcon from './ProjectIcon.svelte';
	// `query` keeps the chosen version and loader on the way to a download.
	let { items, query = '' }: { items: Listed[]; query?: string } = $props();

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
				play(row, { transform: [`translateY(${from - row.offsetTop}px)`, 'translateY(0px)'] });
		}
		before = undefined;
	});
</script>

<ul bind:this={list}>
	{#each items as item (item.id)}
		<li data-id={item.id}>
			<ProjectIcon icon={item.picture} type={item.type as ProjectType} />
			<div class="what">
				<h3><a href="/projects/{item.slug}{query}">{item.title}</a></h3>
				<p>{item.summary}</p>
			</div>
			<dl>
				<div>
					<dt class="visually-hidden">Type</dt>
					<dd>{TYPES[item.type as ProjectType]?.one ?? item.type}</dd>
				</div>
				<div>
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
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		grid-template-columns: 3rem minmax(0, 1fr);
		align-items: center;
		gap: 0.25rem 0.9rem;
		padding: 0.75rem 0.9rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li:hover {
		background: var(--hover);
	}
	h3 {
		font-size: 1rem;
		font-weight: 500;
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
		text-decoration: underline;
	}
	a:focus-visible {
		outline: none;
	}
	a:focus-visible::after {
		outline: var(--focus);
		outline-offset: -3px;
	}
	p {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		color: var(--ink-2);
		overflow-wrap: anywhere;
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		grid-column: 2;
		gap: 0 1rem;
		color: var(--ink-2);
		font-size: var(--small);
	}
	@container (min-width: 56rem) {
		li {
			grid-template-columns: 3rem minmax(0, 1fr) 32rem;
		}
		dl {
			display: grid;
			grid-template-columns: 6.5rem 8.5rem minmax(0, 1fr) 5.5rem;
			grid-column: 3;
			gap: 0.75rem;
		}
		dl div:last-child {
			text-align: end;
		}
		p {
			-webkit-line-clamp: 1;
			line-clamp: 1;
		}
	}
</style>
