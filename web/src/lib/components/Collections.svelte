<script lang="ts">
	import { projectCount, SEEN } from '#lib/collections.ts';
	import { formatAgo } from '#lib/content.ts';
	import type { Collection } from '#lib/server/api.ts';
	import Icon from './Icon.svelte';
	// `own` also says who can see each of them.
	let { items, own = false }: { items: Collection[]; own?: boolean } = $props();
</script>

<ul>
	{#each items as c (c.id)}
		<li>
			<span class="mark"><Icon name="bookmark" /></span>
			<div>
				<h3><a href="/collections/{c.id}">{c.name}</a></h3>
				{#if c.description}<p>{c.description}</p>{/if}
			</div>
			<footer>
				<span>{projectCount(c.projects)}</span>
				{#if own}<span><Icon name={SEEN[c.visibility].icon} />{SEEN[c.visibility].label}</span>{/if}
				<span class="when">
					<Icon name="history" /><time datetime={c.updated_at}>{formatAgo(c.updated_at)}</time>
				</span>
			</footer>
		</li>
	{/each}
</ul>

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(20rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		grid-template-rows: 1fr auto;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 1rem;
		padding: 1.1rem;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	li:hover {
		border-color: var(--line-strong);
	}
	.mark {
		display: grid;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: 0.8rem;
		background: var(--marker);
		font-size: 1.4rem;
	}
	h3 {
		font-size: 1.125rem;
		font-weight: 600;
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: 1.1rem;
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
		margin-top: 0.15rem;
		color: var(--ink-2);
	}
	footer {
		display: flex;
		flex-wrap: wrap;
		grid-column: 1 / -1;
		gap: 0.35rem 1.1rem;
		color: var(--ink-2);
		font-size: var(--small);
	}
	footer span {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
	}
	.when {
		margin-inline-start: auto;
	}
</style>
