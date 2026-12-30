<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';

	let { data } = $props();
</script>

<Head title="{data.title}, documentation" />

<div class="stack">
	<div><a class="button quiet" href="/docs"><Icon name="back" />Documentation</a></div>
	<h1>{data.title}</h1>
	<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
	<div class="prose panel">{@html data.body}</div>
	<p class="muted">
		<a href="https://github.com/SkyTeamExec/modkitsu/blob/main/{data.source}">Suggest a change on GitHub</a>
	</p>
</div>

<style>
	/* Commands and tables are wider than a phone. */
	.prose :global(:is(pre, table)) {
		display: block;
		max-width: 100%;
		overflow-x: auto;
	}
</style>
