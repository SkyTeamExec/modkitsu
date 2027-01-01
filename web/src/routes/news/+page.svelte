<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Post from '#lib/components/Post.svelte';

	let { data } = $props();
</script>

<Head title="News" about="What is new on ModKitsu, told by the people who make it." />

<div class="stack">
	<header>
		<div>
			<h1>News</h1>
			<p>What is new on ModKitsu, told by the people who make it.</p>
		</div>
		<a class="button" href="/changelog"><Icon name="calendar" />Changelog</a>
	</header>
	{#if data.posts === null}
		<Notice><p>The news cannot be loaded right now. Try again in a few minutes.</p></Notice>
	{:else if !data.posts.length}
		<EmptyState title="Nothing has been published yet"><p>Look again later.</p></EmptyState>
	{/if}
	<Parts items={data.posts ?? []} name="page" size={10} label="Pages of news">
		{#snippet children(shown)}
			<ul>
				{#each shown as post, n (post.slug)}
					<li class={{ first: n === 0 }}><Post {post} lead={n === 0} /></li>
				{/each}
			</ul>
		{/snippet}
	</Parts>
</div>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	header p {
		margin-top: 0.35rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr));
		gap: 1.25rem;
		padding: 0;
		list-style: none;
	}
	.first {
		grid-column: 1 / -1;
	}
</style>
