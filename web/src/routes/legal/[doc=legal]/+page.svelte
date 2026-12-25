<script lang="ts">
	import Notice from '#lib/components/Notice.svelte';

	let { data } = $props();
</script>

<svelte:head>
	<title>{data.title} (draft) | ModKitsu</title>
	<meta name="robots" content="noindex" />
</svelte:head>

<div class="stack">
	<h1>{data.title}</h1>
	<Notice>
		<p>
			<strong>Draft for legal review.</strong> No lawyer has checked this text and it is not in force yet.
		</p>
	</Notice>
	<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
	<div class="prose">{@html data.body}</div>
</div>
