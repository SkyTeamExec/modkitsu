<script lang="ts" module>
	import type { ProjectType } from '#lib/content.ts';
	import type { Picture } from '#lib/server/images.ts';
	export type Case = {
		id: string;
		title: string;
		type: ProjectType;
		icon: Picture | null;
		by: string;
		since: string;
	};
</script>

<script lang="ts" generics="T extends Case">
	import type { Snippet } from 'svelte';
	import { formatDate, TYPES } from '#lib/content.ts';
	import ProjectIcon from './ProjectIcon.svelte';
	let { items, state, about }: { items: T[]; state: Snippet<[T]>; about?: Snippet<[T]> } = $props();
</script>

<!-- What waits for a moderator. The whole card leads to the item. -->
<ul>
	{#each items as item (item.id)}
		<li class="panel">
			<ProjectIcon icon={item.icon} type={item.type} />
			<div class="what">
				<h3><a href="/moderation/items/{item.id}">{item.title}</a></h3>
				<p class="muted">
					{TYPES[item.type].one} from {item.by}, since
					<time datetime={item.since}>{formatDate(item.since)}</time>
				</p>
				{@render about?.(item)}
			</div>
			<div class="state">{@render state(item)}</div>
		</li>
	{/each}
</ul>

<style>
	ul {
		display: grid;
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li {
		--size: 3.5rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: start;
		gap: 0.5rem 1rem;
		padding: 1rem;
	}
	li:hover {
		border-color: var(--line-strong);
	}
	h3 {
		font-size: 1.125rem;
		font-weight: 600;
	}
	h3 a {
		color: inherit;
		text-decoration: none;
	}
	h3 a::after {
		position: absolute;
		inset: 0;
		border-radius: inherit;
		content: '';
	}
	h3 a:hover {
		text-decoration: underline;
	}
	h3 a:focus-visible {
		outline: none;
	}
	h3 a:focus-visible::after {
		border-radius: var(--radius-lg);
		outline: var(--focus);
		outline-offset: 2px;
	}
	.state {
		grid-column: 2;
	}
	@container (min-width: 40rem) {
		li {
			grid-template-columns: auto minmax(0, 1fr) auto;
			align-items: center;
		}
		.state {
			grid-column: 3;
		}
	}
</style>
