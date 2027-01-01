<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Copy from '#lib/components/Copy.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import LogView from '#lib/components/LogView.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let log = $derived(data.log);
</script>

<!-- For whoever has the link, not for search engines. -->
<Head title={log.title} about="A log of Minecraft that somebody shared to be helped." index={false} />

<div class="stack">
	<header>
		<div>
			<h1>{log.title}</h1>
			<p class="muted">
				Shared on <time datetime={log.created_at}>{formatDate(log.created_at)}</time>, deleted by itself on
				<time datetime={log.expires_at}>{formatDate(log.expires_at)}</time>. Tokens, addresses and the names
				of folders are left out.
			</p>
		</div>
		<div class="row">
			<Copy text={page.url.origin + page.url.pathname} what="Link" label="Copy link" />
			{#if data.removes}
				<form method="POST" {@attach enhance(submit('Log deleted'))}>
					<button
						class="quiet danger"
						data-tip="Delete"
						data-confirm="Delete {log.title}? Its link stops working for everybody."
						data-action="Delete"
					>
						<Icon name="trash" /><span class="visually-hidden">Delete {log.title}</span>
					</button>
				</form>
			{/if}
		</div>
	</header>
	<Problem problem={form?.problem} />
	<LogView text={log.text} name={log.title}>
		{#snippet actions()}<Copy text={log.text} what="Log" label="Copy" />{/snippet}
	</LogView>
</div>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: start;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	header > div:first-child {
		display: grid;
		gap: 0.35rem;
		flex: 1 1 20rem;
		min-width: 0;
	}
	h1 {
		overflow-wrap: anywhere;
	}
</style>
