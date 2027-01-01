<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import type { components } from '#lib/api/schema.d.ts';
	import Badge from '#lib/components/Badge.svelte';
	import Banner from '#lib/components/Banner.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import FileDrop from '#lib/components/FileDrop.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { formatDate } from '#lib/content.ts';
	import { send } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	type Post = components['schemas']['NewsPost'];
	let { data } = $props();

	const today = () => new Date().toISOString().slice(0, 10);
	const empty = () => ({ id: '', title: '', summary: '', body: '', date: '', banner: '' });
	let draft = $state(empty());
	let open = $state(false);
	let busy = $state(false);
	let files = $state<FileList>();

	function write() {
		draft = empty();
		files = undefined;
		open = true;
	}
	async function edit(post: Post) {
		// The list leaves the texts out.
		const answer = await fetch(`/v1/news/${post.slug}`).catch(() => undefined);
		if (!answer?.ok) return toast('The post could not be loaded. Try again soon.');
		const { body = '' } = (await answer.json()) as Post;
		draft = { ...post, body, date: post.date ?? '' };
		files = undefined;
		open = true;
	}
	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true;
		const { id, title, summary, body } = draft;
		const words = { title, summary, body, date: draft.date || null };
		const answer = id
			? await send<Post>(data.token, 'PUT', `/v1/admin/news/${id}`, words)
			: await send<Post>(data.token, 'POST', '/v1/admin/news', words);
		if (answer.ok) {
			// A picture that is refused must not make a second post of the next try.
			draft.id = answer.data.id;
			const picture = files?.[0];
			if (!picture || (await send(data.token, 'PUT', `/v1/admin/news/${draft.id}/banner`, picture)).ok) {
				open = false;
				toast('Post saved');
			}
			await refreshAll();
		}
		busy = false;
	}
	async function remove(post: Post) {
		if (!(await send(data.token, 'DELETE', `/v1/admin/news/${post.id}`)).ok) return;
		await refreshAll();
		toast('Post deleted');
	}
	const stage = (date: string | null) => (!date ? 'Draft' : date > today() ? 'Scheduled' : 'Published');
</script>

<Head title="Write the news" />

<div class="stack">
	<header class="row top">
		<div>
			<h1>News</h1>
			<p class="muted">What the news page says. A post without a day is a draft.</p>
		</div>
		<button class="primary needs-js" onclick={write}><Icon name="plus" />New post</button>
	</header>

	{#if data.posts.length}
		<ul class="panel">
			{#each data.posts as post (post.id)}
				<li>
					<span class="picture">
						{#if post.banner}<img src={post.banner} alt="" width="1200" height="630" loading="lazy" />
						{:else}<Banner seed={post.slug} />{/if}
					</span>
					<div class="said">
						<a class="title" href="/news/{post.slug}">{post.title}</a>
						<span class="muted">{post.date ? formatDate(post.date) : 'No day yet'}</span>
					</div>
					<Badge tone={stage(post.date) === 'Published' ? 'ok' : 'neutral'}>{stage(post.date)}</Badge>
					<button class="needs-js" onclick={() => edit(post)}>
						<Icon name="edit" />Edit<span class="visually-hidden"> {post.title}</span>
					</button>
					<form
						class="needs-js"
						onsubmit={(e) => {
							e.preventDefault();
							void remove(post);
						}}
					>
						<button
							class="quiet danger"
							data-confirm="Delete {post.title}? Its address stops working."
							data-action="Delete"
						>
							<Icon name="trash" />Delete<span class="visually-hidden"> {post.title}</span>
						</button>
					</form>
				</li>
			{/each}
		</ul>
	{:else}
		<EmptyState title="No posts yet"><p>Press New post to write the first one.</p></EmptyState>
	{/if}
</div>

<Dialog bind:open title={draft.id ? 'Edit the post' : 'New post'}>
	<form class="stack" onsubmit={save}>
		<Field label="Title">
			{#snippet control(attrs)}
				<input bind:value={draft.title} required maxlength="120" {...attrs} />
			{/snippet}
		</Field>
		<Field label="Summary" hint="One or two sentences, shown in the list of news.">
			{#snippet control(attrs)}
				<textarea bind:value={draft.summary} rows="2" required maxlength="300" {...attrs}></textarea>
			{/snippet}
		</Field>
		<Field label="Text" hint="Markdown: # for a heading, **bold**, [a link](https://…).">
			{#snippet control(attrs)}
				<textarea bind:value={draft.body} rows="12" required maxlength="50000" {...attrs}></textarea>
			{/snippet}
		</Field>
		<Field
			label="Published from"
			hint="Empty keeps it a draft. A later day publishes it then, at midnight UTC."
		>
			{#snippet control(attrs)}
				<input type="date" bind:value={draft.date} {...attrs} />
			{/snippet}
		</Field>
		<Field
			label="Picture"
			hint="PNG, JPEG or GIF of at most 1 MiB, cut to 1200 by 630. Without one a landscape is drawn."
		>
			{#snippet control(attrs)}
				<FileDrop accept="image/png,image/jpeg,image/gif" bind:files {...attrs} />
			{/snippet}
		</Field>
		<div class="row">
			<button class="primary" disabled={busy}>Save</button>
			<button type="button" onclick={() => (draft.date = today())}>Set today</button>
		</div>
	</form>
</Dialog>

<style>
	header {
		justify-content: space-between;
	}
	ul {
		padding: 0.25rem 1.25rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		padding-block: 0.75rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.picture {
		flex: 0 0 9rem;
		overflow: hidden;
		aspect-ratio: 1200 / 630;
		border-radius: var(--radius);
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	@media (max-width: 40rem) {
		.picture {
			flex-basis: 100%;
		}
	}
	.said {
		display: grid;
		flex: 1 1 16rem;
		min-width: 0;
	}
	form :global(textarea),
	form :global(input:not([type])) {
		width: 100%;
	}
</style>
