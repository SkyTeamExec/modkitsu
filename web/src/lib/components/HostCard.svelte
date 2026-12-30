<script lang="ts">
	import type { Snippet } from 'svelte';
	import Banner from './Banner.svelte';
	import HostIcon from './HostIcon.svelte';
	import Status from './Status.svelte';
	// A server or a node among others. The whole card opens it.
	type Props = {
		id: string;
		href: string;
		name: string;
		status: string;
		loader?: string;
		meters: { label: string; value: number; max: number; say: string }[];
		facts: Snippet;
		action?: Snippet;
	};
	let { id, href, name, status, loader, meters, facts, action }: Props = $props();
</script>

<li>
	<div class="band"><Banner seed={id} /></div>
	<HostIcon {loader} />
	<div class="name">
		<h2><a {href}>{name}</a></h2>
		<Status {status} />
	</div>
	<div class="facts">{@render facts()}</div>
	<dl>
		{#each meters as m (m.label)}
			<div>
				<dt>{m.label}</dt>
				<dd>{m.say}</dd>
				<dd class="bar" aria-hidden="true">
					<i style:width="{Math.min(100, (m.value / m.max) * 100 || 0)}%"></i>
				</dd>
			</div>
		{/each}
	</dl>
	{#if action}<div class="action">{@render action()}</div>{/if}
</li>

<style>
	li {
		--band: 4.5rem;
		--size: 3.75rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		grid-template-rows: auto auto 1fr auto;
		gap: 0.75rem 0.9rem;
		overflow: hidden;
		padding: calc(var(--band) - 1.25rem) 1rem 1rem;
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
		position: absolute;
		inset: 0 0 auto;
		height: var(--band);
	}
	li > :global(.host-icon) {
		position: relative;
		outline: 4px solid var(--surface);
	}
	.name {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		align-self: end;
		justify-content: space-between;
		gap: 0 0.75rem;
		padding-top: 1.5rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	h2 a {
		color: inherit;
		text-decoration: none;
	}
	h2 a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
	}
	li:hover h2 a {
		color: var(--link);
	}
	.facts,
	dl,
	.action {
		grid-column: 1 / -1;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	dl {
		display: grid;
		align-content: start;
		gap: 0.6rem;
	}
	dl div {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0.25rem 1rem;
		font-size: var(--small);
	}
	dt {
		color: var(--ink-2);
	}
	dd {
		font-variant-numeric: tabular-nums;
	}
	.bar {
		flex-basis: 100%;
		height: 0.4rem;
		overflow: hidden;
		border-radius: 99rem;
		background: var(--line);
	}
	.bar i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: var(--accent);
	}
	.action {
		/* Above the link that covers the card. */
		position: relative;
		z-index: 1;
		display: flex;
		gap: 0.5rem;
		width: max-content;
	}
</style>
