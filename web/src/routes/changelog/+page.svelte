<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
</script>

<svelte:head>
	<title>Changelog | ModKitsu</title>
	<meta name="description" content="Everything that was added, changed and fixed on ModKitsu, day by day." />
</svelte:head>

<div class="stack">
	<div class="row head">
		<h1>Changelog</h1>
		<div class="row">
			<a class="button" href="/news">News</a>
			<a class="button" href="https://github.com/SkyTeamExec/modkitsu"><Icon name="code" />Source code</a>
		</div>
	</div>
	<Parts items={data.entries} name="page" size={10} label="Pages of the changelog">
		{#snippet children(shown)}
			<ol>
				{#each shown as entry (entry.day)}
					<li>
						<h2><time datetime={entry.day}>{formatDate(entry.day)}</time></h2>
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
						<div class="prose panel">{@html entry.body}</div>
					</li>
				{/each}
			</ol>
		{/snippet}
	</Parts>
</div>

<style>
	.head {
		justify-content: space-between;
	}
	ol {
		display: grid;
		gap: 2rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.75rem 2rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	@container (min-width: 52rem) {
		li {
			grid-template-columns: 9rem minmax(0, 46rem);
		}
		h2 {
			position: sticky;
			top: 6rem;
			align-self: start;
			padding-top: 1.5rem;
		}
	}
</style>
