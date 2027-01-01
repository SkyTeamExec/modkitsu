<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Copy from '#lib/components/Copy.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<Head title="Logs you share" />

<div class="stack">
	<Problem problem={form?.problem} />
	{#if data.logs.length}
		<div class="row">
			<p>Whoever has the link of a log can read it. Each is deleted after three months.</p>
			<a class="button" href="/logs/new">Share a log</a>
		</div>
		<h2 class="visually-hidden">Logs you share</h2>
		<ul class="panel">
			{#each data.logs as log (log.id)}
				<li>
					<div>
						<a class="title" href="/logs/{log.id}">{log.title}</a>
						<span class="muted">
							Shared on {formatDate(log.created_at)}, deleted on {formatDate(log.expires_at)}
						</span>
					</div>
					<Copy text="{page.url.origin}/logs/{log.id}" what="Link" label="Copy link" />
					<form method="POST" {@attach enhance(submit('Log deleted'))}>
						<button
							class="quiet danger"
							name="id"
							value={log.id}
							data-tip="Delete"
							data-confirm="Delete {log.title}? Its link stops working for everybody."
							data-action="Delete"
						>
							<Icon name="trash" /><span class="visually-hidden">Delete {log.title}</span>
						</button>
					</form>
				</li>
			{/each}
		</ul>
	{:else}
		<EmptyState title="No shared logs">
			<p>When the game does not start, share its log from ModKitsu Launcher: an instance, then Logs.</p>
			<a class="button primary" href="/logs/new">Share a log</a>
			<a class="button" href="/launcher">Get the launcher</a>
		</EmptyState>
	{/if}
</div>

<style>
	ul {
		padding: 0.35rem 1rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.75rem;
		padding-block: 0.7rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li > div {
		display: grid;
		flex: 1 1 14rem;
		justify-items: start;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	li .muted {
		font-size: var(--small);
	}
</style>
