<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { enhance } from '$app/forms';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { asker } from '#lib/friends.ts';
	import { submit } from '#lib/form.ts';
	import { NOTICES } from '#lib/notices.ts';

	let { data, form } = $props();
	type Item = (typeof data.items)[number];
	const monthName = new Intl.DateTimeFormat('en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' });
	/** What is unread first, then the rest by month. */
	let groups = $derived.by(() => {
		const all: { title: string; fresh: boolean; items: Item[] }[] = [];
		const fresh = data.items.filter((n) => !n.read);
		if (fresh.length) all.push({ title: 'Unread', fresh: true, items: fresh });
		for (const n of data.items) {
			if (!n.read) continue;
			const title = monthName.format(new Date(n.created_at));
			const last = all.at(-1);
			if (last?.title === title) last.items.push(n);
			else all.push({ title, fresh: false, items: [n] });
		}
		return all;
	});
</script>

<Head title="Inbox" />

<div class="stack">
	<header class="row">
		<div>
			<h1>Inbox</h1>
			{#if data.items.length}
				<p class="muted">
					{data.waiting ? `${data.waiting} unread` : 'You have read everything'}
				</p>
			{/if}
		</div>
		<div class="row">
			<a class="button" href="/settings/notifications"><Icon name="settings" />Preferences</a>
			{#if data.waiting}
				<form method="POST" action="?/read" {@attach enhance(submit())}>
					<button class="primary"><Icon name="check" />Mark all as read</button>
				</form>
			{/if}
		</div>
	</header>
	<Problem problem={form?.problem} />
	{#if data.items.length}
		<form method="POST" action="?/read" class="stack" {@attach enhance(submit())}>
			{#each groups as { title, fresh, items } (title)}
				<section class={['panel', { fresh }]}>
					<h2>{title}</h2>
					<ul>
						{#each items as n (n.id)}
							<li>
								<span class="mark"><Icon name={NOTICES[n.kind].icon} /></span>
								<div>
									<p class="muted">{NOTICES[n.kind].short}</p>
									<a href={n.link}>{n.message}</a>
								</div>
								<time class="muted" datetime={n.created_at}>{formatDate(n.created_at)}</time>
								{#if asker(n)}
									<div class="answers">
										<button class="primary" formaction="?/accept" name="friend" value={asker(n)}>
											Accept
										</button>
										<button class="danger" formaction="?/decline" name="friend" value={asker(n)}>
											Decline
										</button>
									</div>
								{/if}
								{#if fresh}
									<button name="id" value={n.id}>
										Mark read<span class="visually-hidden">: {n.message}</span>
									</button>
								{/if}
							</li>
						{/each}
					</ul>
				</section>
			{/each}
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
	header {
		justify-content: space-between;
		gap: 1rem;
	}
	/* The name of the group on the left, what belongs to it on the right. */
	section {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.5rem 1.5rem;
		padding: 1.25rem 0.75rem 0.75rem;
	}
	h2 {
		padding-inline: 0.6rem;
		font-size: 1.125rem;
	}
	.fresh {
		border-color: var(--accent);
		box-shadow: inset 4px 0 0 var(--accent);
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.35rem 1rem;
		padding: 0.75rem 0.6rem;
		border-radius: 0.8rem;
		overflow-wrap: anywhere;
	}
	li:hover {
		background: var(--hover);
	}
	li > div:not(.answers) {
		grid-column: 2 / -1;
	}
	li p,
	time {
		font-size: var(--small);
	}
	time {
		grid-column: 2;
	}
	.mark {
		display: grid;
		place-items: center;
		width: 2.75rem;
		height: 2.75rem;
		border-radius: 0.7rem;
		background: var(--ground);
		color: var(--ink-2);
	}
	.fresh .mark {
		background: var(--accent);
		color: var(--on-accent);
	}
	li a {
		color: var(--ink);
		text-decoration: none;
	}
	.fresh a {
		font-weight: 600;
	}
	/* The whole row leads there; its button stays above. */
	li a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: 0.8rem;
	}
	li a:focus-visible {
		outline: none;
	}
	li a:focus-visible::after {
		outline: var(--focus);
		outline-offset: -3px;
	}
	li > button {
		position: relative;
		grid-column: 3;
	}
	/* Above the link that covers the row, on a line of its own. */
	li > .answers {
		position: relative;
		grid-column: 2 / -1;
		justify-content: start;
	}
	@container (min-width: 44rem) {
		li {
			grid-template-columns: auto minmax(0, 1fr) auto auto;
		}
		li > div:not(.answers),
		time,
		li > button {
			grid-column: auto;
		}
	}
	@container (min-width: 60rem) {
		section {
			grid-template-columns: 10rem minmax(0, 1fr);
			padding-top: 0.75rem;
		}
		h2 {
			padding-block: 1.35rem 0;
		}
	}
</style>
