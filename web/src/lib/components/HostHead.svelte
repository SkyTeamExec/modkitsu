<script lang="ts">
	import type { ComponentProps, Snippet } from 'svelte';
	import Banner from './Banner.svelte';
	import HostIcon from './HostIcon.svelte';
	import Icon from './Icon.svelte';
	import Status from './Status.svelte';
	import Tabs from './Tabs.svelte';
	// The head of a server or a node: its landscape, what it is, what can be done with it, its pages.
	type Props = {
		id: string;
		name: string;
		status: string;
		loader?: string;
		back: string;
		tabs: ComponentProps<typeof Tabs>['tabs'];
		facts: Snippet;
		actions?: Snippet;
	};
	let { id, name, status, loader, back, tabs, facts, actions }: Props = $props();
</script>

<header>
	<div class="band"><Banner seed={id} /></div>
	<a class="button back" data-back href={back}><Icon name="left" />Back</a>
	<div class="head">
		<HostIcon {loader} />
		<div class="what">
			<h1>{name}</h1>
			<div class="facts">
				<strong><Status {status} /></strong>
				{@render facts()}
			</div>
		</div>
		{#if actions}<div class="actions">{@render actions()}</div>{/if}
	</div>
	<Tabs label={loader ? 'Server' : 'Node'} {tabs} />
</header>

<style>
	header {
		--band: clamp(8rem, 15cqw, 10rem);
		position: relative;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	.band {
		position: absolute;
		inset: 0 0 auto;
		height: var(--band);
	}
	/* On the picture, where the page begins. */
	.back {
		position: absolute;
		z-index: 1;
		top: 0.75rem;
		left: 0.75rem;
		box-shadow: var(--shadow);
	}
	.head {
		--size: 4.5rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 0.75rem 1rem;
		padding: calc(var(--band) - 2rem) 1rem 1rem;
	}
	.head > :global(.host-icon) {
		outline: 5px solid var(--surface);
	}
	.what {
		display: contents;
	}
	h1 {
		align-self: end;
		font-size: 1.625rem;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem 1.25rem;
		color: var(--ink-2);
	}
	.facts strong {
		color: var(--ink);
		font-weight: 500;
	}
	.facts > :global(span) {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
	.facts,
	.actions {
		grid-column: 1 / -1;
	}
	/* The tabs stand on the lower edge of the panel. */
	header > :global(nav ul) {
		padding-inline: 0.25rem;
		border-top: 1px solid var(--line);
		border-bottom: 0;
	}
	@media (min-width: 48rem) {
		.head {
			--size: 6rem;
			column-gap: 1.25rem;
			padding: calc(var(--band) - 2.25rem) 1.5rem 1.25rem;
		}
		.what {
			display: grid;
			align-self: end;
			gap: 0.35rem;
		}
		h1 {
			font-size: 1.875rem;
		}
		header > :global(nav ul) {
			padding-inline: 0.75rem;
		}
	}
	/* Measured without the sidebar. */
	@container (min-width: 52rem) {
		.head {
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		.actions {
			grid-column: 3;
			align-self: end;
		}
	}
</style>
