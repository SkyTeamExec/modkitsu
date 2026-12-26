<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Draft from '../Draft.svelte';

	let { data } = $props();
</script>

<Head title="{data.title} (draft)" />

<h1>{data.title}</h1>
<Draft />
<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
<div class="prose panel">{@html data.body}</div>
