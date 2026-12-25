<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Field from '#lib/components/Field.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<svelte:head><title>Comments on {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack narrow">
	<h2>Comments</h2>
	{#if data.signedIn}
		<form
			method="POST"
			action="?/post"
			class="stack"
			{@attach enhance(submit('Comment posted', { reset: true }))}
		>
			<input type="hidden" name="key" value={data.key} />
			<Field label="Your comment" hint="Markdown works here.">
				{#snippet control(attrs)}
					<textarea name="body_md" required maxlength="10000" value={form?.body_md ?? ''} {...attrs}
					></textarea>
				{/snippet}
			</Field>
			<div><button class="primary">Post comment</button></div>
		</form>
	{:else}
		<p><a href="/signin?next={encodeURIComponent(page.url.pathname)}">Sign in to comment</a></p>
	{/if}
	<Problem problem={form?.problem} />

	{#if data.comments.length}
		<ol>
			{#each data.comments as c (c.id)}
				<li>
					<article class="stack" aria-label="Comment by {c.author}">
						<header class="row">
							<strong>{c.author}</strong>
							<time class="muted" datetime={c.created_at}>{formatDate(c.created_at)}</time>
							{#if c.mayRemove}
								<form method="POST" action="?/remove" {@attach enhance(submit('Comment removed'))}>
									<button class="quiet" name="id" value={c.id}>
										Remove<span class="visually-hidden"> comment by {c.author}</span>
									</button>
								</form>
							{/if}
						</header>
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
						<div class="prose">{@html c.body}</div>
					</article>
				</li>
			{/each}
		</ol>
	{:else}
		<p class="muted">Nobody has commented yet.</p>
	{/if}
	<Pages next={data.next} first="Newest comments" more="Older comments" />
</section>

<style>
	ol {
		padding: 0;
		list-style: none;
	}
	li {
		padding: 1rem 0;
		border-top: 1px solid var(--line);
		overflow-wrap: anywhere;
	}
	header form {
		margin-inline-start: auto;
	}
</style>
