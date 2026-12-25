<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<svelte:head><title>Notifications | ModKitsu</title></svelte:head>

<div class="stack narrow">
	<div class="row head">
		<h1>Notifications</h1>
		<a href="/settings/notifications">Choose what you hear about</a>
	</div>
	<Problem problem={form?.problem} />
	<form method="POST" action="?/read" {@attach enhance(submit())}>
		{#if data.waiting}<button>Mark all as read</button>{/if}
		{#if data.items.length}
			<ul>
				{#each data.items as n (n.id)}
					<li>
						<div>
							{#if !n.read}<Badge tone="warn">New</Badge>{/if}
							<a href={n.link}>{n.message}</a>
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
		{/if}
	</form>
	{#if !data.items.length}
		<EmptyState title="Nothing yet">
			<p>Follow a project, and you hear here about its new versions.</p>
			<a class="button" href="/search">Explore projects</a>
		</EmptyState>
	{/if}
	<Pages next={data.next} first="Newest" more="Older" />
</div>

<style>
	.head {
		justify-content: space-between;
	}
	ul {
		margin-top: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem 1rem;
		padding: 0.75rem 0;
		border-top: 1px solid var(--line);
		overflow-wrap: anywhere;
	}
	li div {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.25rem 0.75rem;
		min-width: 0;
	}
	time {
		font-size: var(--small);
	}
</style>
