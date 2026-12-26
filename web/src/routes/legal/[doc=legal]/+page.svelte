<script lang="ts">
	import Draft from '../Draft.svelte';

	let { data } = $props();
</script>

<svelte:head><title>{data.title} (draft) | ModKitsu</title></svelte:head>

<h1>{data.title}</h1>
<Draft />
<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
<div class="prose panel">{@html data.body}</div>
