<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { NOTICES } from '#lib/notices.ts';

	let { data, form } = $props();
</script>

<Head title="Inbox" />

<div class="page stack">
	<div class="row head">
		<h1>Inbox</h1>
		<a class="button" href="/settings/notifications"><Icon name="settings" />Choose what you hear about</a>
	</div>
	<Problem problem={form?.problem} />
	{#if data.items.length}
		<form method="POST" action="?/read" class="panel" {@attach enhance(submit())}>
			<div class="row head">
				<p>{data.waiting ? `${data.waiting} unread` : 'You have read everything'}</p>
				{#if data.waiting}<button><Icon name="check" />Mark all as read</button>{/if}
			</div>
			<ul>
				{#each data.items as n (n.id)}
					<li class={{ unread: !n.read }}>
						<span class="mark"><Icon name={NOTICES[n.kind].icon} /></span>
						<div>
							<a href={n.link}>{n.message}</a>
							{#if !n.read}<Badge tone="warn">New</Badge>{/if}
							<time class="muted" datetime={n.created_at}>{formatDate(n.created_at)}</time>
						</div>
						{#if !n.read}
							<button class="quiet" name="id" value={n.id}>
								Mark read<span class="visually-hidden">: {n.message}</span>
							</button>
						{/if}
					</li>
				{/each}
			</ul>
		</form>
	{:else}
		<EmptyState title="Nothing yet">
			<p>Follow a project, and you hear here about its new versions.</p>
			<a class="button" href="/search">Explore projects</a>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</div>

<style>
	.page {
		max-width: 56rem;
	}
	.head {
		justify-content: space-between;
	}
	form {
		padding: 1rem;
	}
	form .head {
		min-height: 2.75rem;
		padding-inline-start: 0.6rem;
		font-weight: 500;
	}
	time {
		flex-basis: 100%;
		font-size: var(--small);
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: center;
		gap: 0.25rem 0.9rem;
		padding: 0.6rem;
		border-radius: 0.8rem;
		overflow-wrap: anywhere;
	}
	li:hover {
		background: var(--hover);
	}
	li div {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.75rem;
	}
	.mark {
		display: grid;
		place-items: center;
		width: 2.5rem;
		height: 2.5rem;
		border-radius: 0.7rem;
		background: var(--ground);
		color: var(--ink-2);
	}
	.unread .mark {
		background: var(--chosen);
		color: var(--on-chosen);
	}
	a:not(.button) {
		color: var(--ink-2);
		text-decoration: none;
	}
	.unread a {
		color: var(--ink);
		font-weight: 500;
	}
	/* The whole row leads there; its button stays above. */
	li a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
	}
	li a:focus-visible {
		outline: none;
	}
	li:has(a:focus-visible) {
		outline: var(--focus);
		outline-offset: -3px;
	}
	li button {
		position: relative;
		grid-column: 2;
		justify-self: start;
		margin-inline-start: -0.9rem;
	}
	@container (min-width: 40rem) {
		li {
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		li button {
			grid-column: auto;
			margin: 0;
		}
	}
</style>
