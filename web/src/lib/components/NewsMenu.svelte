<script lang="ts">
	import { enhance } from '$app/forms';
	import { formatDate } from '#lib/content.ts';
	import { stay } from '#lib/form.ts';
	import { asker } from '#lib/friends.ts';
	import { NOTICES } from '#lib/notices.ts';
	import { menu } from '#lib/popup.ts';
	import type { components } from '#lib/api/schema.d.ts';
	import Icon from './Icon.svelte';

	// What came last, without leaving the page. The page of the inbox has the rest.
	type Item = { id: string; kind: components['schemas']['preference']['kind'] } & Record<
		'message' | 'link' | 'created_at',
		string
	> & { read: boolean };
	let {
		items,
		unread,
		element = $bindable()
	}: { items: Item[]; unread: number; element?: HTMLElement } = $props();
</script>

<div id="news" popover="auto" class="pop news" bind:this={element} ontoggle={menu}>
	<header>
		<h2>Inbox</h2>
		{#if unread}
			<form method="POST" action="/notifications?/read" {@attach enhance(stay())}>
				<button class="quiet"><Icon name="check" />Mark all as read</button>
			</form>
		{/if}
	</header>
	{#if items.length}
		<ul>
			{#each items as n (n.id)}
				<li class={{ fresh: !n.read }}>
					<Icon name={NOTICES[n.kind].icon} />
					<div>
						<a href={n.link}>{n.message}</a>
						<small>
							{NOTICES[n.kind].short} · <time datetime={n.created_at}>{formatDate(n.created_at)}</time>
						</small>
						{#if asker(n)}
							<form method="POST" action="/notifications?/accept" {@attach enhance(stay('Done'))}>
								<input type="hidden" name="friend" value={asker(n)} />
								<button class="primary">Accept</button>
								<button class="danger" formaction="/notifications?/decline">Decline</button>
							</form>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted none">Nothing yet.</p>
	{/if}
	<a class="button all" href="/notifications">See all</a>
</div>

<style>
	.news {
		width: min(23rem, 100vw - 1rem);
		overflow-y: auto;
		overscroll-behavior: contain;
		padding: 0.5rem;
	}
	.news:popover-open {
		display: grid;
		align-content: start;
		gap: 0.5rem;
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
		padding-inline-start: 0.5rem;
	}
	h2 {
		font-size: 1rem;
	}
	ul {
		display: grid;
		gap: 0.15rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		gap: 0.75rem;
		padding: 0.6rem;
		border-radius: 0.6rem;
		overflow-wrap: anywhere;
	}
	li:hover {
		background: var(--hover);
	}
	li > :global(svg) {
		flex: none;
		margin-top: 0.2rem;
		color: var(--ink-2);
	}
	li > div {
		display: grid;
		justify-items: start;
		gap: 0.2rem;
		min-width: 0;
	}
	li a {
		color: var(--ink);
		text-decoration: none;
	}
	li a:hover {
		text-decoration: underline;
	}
	.fresh a {
		font-weight: 600;
	}
	.fresh > :global(svg) {
		color: var(--accent);
	}
	small {
		color: var(--ink-2);
	}
	li form {
		display: flex;
		gap: 0.5rem;
		margin-top: 0.25rem;
	}
	.none {
		padding: 1.25rem;
		text-align: center;
	}
	.all {
		justify-content: center;
	}
</style>
