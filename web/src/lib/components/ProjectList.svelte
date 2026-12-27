<script lang="ts" module>
	type Fact = { label: string; svg?: string; icon?: ProjectType };
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import { formatAgo, formatCount, formatDate, TYPES, VISIBILITIES, type ProjectType } from '#lib/content.ts';
	import { play } from '#lib/motion.ts';
	import { category, loader } from '#lib/tags.ts';
	import type { Card } from '#lib/shapes.ts';
	import Badge from './Badge.svelte';
	import Band from './Band.svelte';
	import Icon from './Icon.svelte';
	import Mark from './Mark.svelte';
	import Pill from './Pill.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	// `query` keeps the chosen version and loader on the way to a download. `cards` sets the projects
	// side by side, each under a picture of it. `action` is a button for each one. `manage` is for the
	// team: it leads to the pages behind each project and says who can see it. `lead` is where a card
	// leads instead.
	type Props = {
		items: Card[];
		query?: string;
		cards?: boolean;
		manage?: boolean;
		action?: Snippet<[Card]>;
		lead?: (item: Card) => { href: string };
	};
	let {
		items,
		query = '',
		cards = false,
		manage = false,
		action,
		lead = ({ slug }) => ({ href: `${manage ? '/dashboard' : '/projects'}/${slug}${query}` })
	}: Props = $props();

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

	/** What it is, then what it is about: the loader decides whether somebody can use it at all. */
	const facts = (item: Card): Fact[] => [
		{ label: TYPES[item.type]?.one ?? item.type, icon: item.type },
		...item.loaders.map((id) => ({ label: loader(id)?.name ?? id, svg: loader(id)?.icon })),
		...item.categories.map((id) => ({ label: category(id)?.name ?? id, svg: category(id)?.icon }))
	];
	let keep = $derived(cards ? 3 : 5);
</script>

<ul bind:this={list} class={{ cards }}>
	{#each items as item (item.id)}
		{let all = $derived(facts(item))}
		{let rest = $derived(all.slice(keep).map((f) => f.label))}
		<li data-id={item.id}>
			{#if cards}<Band picture={item.picture} scene={item.scene} />{/if}
			{#if manage}
				{let seen = $derived(VISIBILITIES[item.visibility ?? 'draft']!)}
				<div class="seen"><Badge tone={seen.tone}>{seen.label}</Badge></div>
			{/if}
			<ProjectIcon icon={item.picture} type={item.type} />
			<div class="what">
				<div class="name">
					<h3><a {...lead(item)}>{item.title}</a></h3>
					{#if item.by}
						<span>
							by {#if item.by.href}<a href={item.by.href}>{item.by.name}</a>{:else}{item.by.name}{/if}
						</span>
					{/if}
				</div>
				<p>{item.summary}</p>
			</div>
			<div class="facts">
				{#each all.slice(0, keep) as fact (fact.label)}
					<Pill>
						{#if fact.icon}<Icon name={fact.icon} />{:else}<Mark svg={fact.svg ?? ''} />{/if}{fact.label}
					</Pill>
				{/each}
				{#if rest.length}
					<Pill tip={rest.join(', ')}>
						<span aria-hidden="true">+{rest.length}</span><span class="visually-hidden">
							{rest.join(', ')}
						</span>
					</Pill>
				{/if}
			</div>
			<dl>
				<div>
					<dt><Icon name="download" /><span class="visually-hidden">Downloads</span></dt>
					<dd>{formatCount(item.downloads)}</dd>
				</div>
				{#if item.followers !== undefined}
					<div>
						<dt><Icon name="heart" /><span class="visually-hidden">Followers</span></dt>
						<dd>{formatCount(item.followers)}</dd>
					</div>
				{/if}
				{#if item.updated_at}
					<div class="when">
						<dt><Icon name="history" /><span class="visually-hidden">Updated</span></dt>
						<dd>
							<time datetime={item.updated_at} title={formatDate(item.updated_at)}>
								{formatAgo(item.updated_at)}
							</time>
						</dd>
					</div>
				{/if}
			</dl>
			{#if action}<div class="action">{@render action(item)}</div>{/if}
		</li>
	{/each}
</ul>

<style>
	ul {
		container-type: inline-size;
		display: grid;
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li {
		--size: 4rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: start;
		gap: 0.75rem 1rem;
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		transition: border-color 0.15s;
	}
	li:hover {
		border-color: var(--line-strong);
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0 0.5rem;
		overflow-wrap: anywhere;
	}
	h3 {
		font-size: 1.125rem;
		font-weight: 600;
		letter-spacing: -0.01em;
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	/* The whole card is the link; what else can be pressed lies above it. */
	h3 a::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	li:hover h3 a {
		color: var(--link);
	}
	h3 a:focus-visible {
		outline: none;
	}
	h3 a:focus-visible::after {
		border-radius: var(--radius-lg);
		outline: var(--focus);
		outline-offset: -3px;
	}
	.name span {
		color: var(--ink-2);
	}
	.name span a,
	.action {
		position: relative;
		z-index: 1;
	}
	.name span a:hover {
		color: var(--link);
		text-decoration: underline;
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
	.facts,
	dl,
	.action {
		grid-column: 1 / -1;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
	}
	.facts > :global([data-tip]) {
		position: relative;
		z-index: 1;
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem 1.1rem;
		font-variant-numeric: tabular-nums;
	}
	dl div {
		display: flex;
		align-items: center;
		gap: 0.45rem;
		font-weight: 500;
		line-height: 1.25rem;
	}
	dt {
		display: flex;
		color: var(--ink-2);
		font-size: 1.125em;
	}
	.when {
		margin-inline-start: auto;
		color: var(--ink-2);
		font-weight: 400;
	}
	@container (max-width: 39.99rem) {
		/* In the corner instead of on a line of its own. */
		ul:not(.cards) li:has(.action) {
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		ul:not(.cards) .action {
			grid-row: 1;
			grid-column: 3;
			margin: -0.5rem -0.5rem 0 -0.5rem;
		}
	}
	@container (min-width: 40rem) {
		ul:not(.cards) li {
			--size: 6rem;
			grid-template-rows: auto 1fr;
			grid-template-columns: auto minmax(0, 1fr) auto;
			gap: 0.75rem 1.25rem;
		}
		ul:not(.cards) li > :global(.project-icon) {
			grid-row: 1 / 3;
		}
		ul:not(.cards) .facts {
			grid-column: 2;
			align-self: end;
		}
		ul:not(.cards) dl {
			grid-row: 1;
			grid-column: 3;
			justify-content: end;
			max-width: 14rem;
		}
		ul:not(.cards) .when {
			flex-basis: 100%;
			justify-content: end;
		}
		ul:not(.cards) .action {
			grid-row: 2;
			grid-column: 3;
			align-self: end;
			justify-self: end;
		}
	}
	.cards {
		grid-template-columns: repeat(auto-fill, minmax(min(19rem, 100%), 1fr));
		gap: 1rem;
	}
	.cards li {
		--band: 9rem;
		grid-template-rows: auto auto 1fr;
		padding-top: calc(var(--band) + 1rem);
		overflow: hidden;
		border-radius: 1.1rem;
	}
	@media (max-width: 30rem) {
		.cards li {
			--band: 7rem;
		}
	}
	.seen {
		position: absolute;
		top: 0.75rem;
		right: 0.75rem;
	}
	.cards dl {
		align-self: end;
	}
	.cards .action :global(:is(button, .button)) {
		width: 100%;
	}
</style>
