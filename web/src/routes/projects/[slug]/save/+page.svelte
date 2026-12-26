<script lang="ts">
	import Collect from '#lib/components/Collect.svelte';
	import Head from '#lib/components/Head.svelte';
	import Problem from '#lib/components/Problem.svelte';

	let { data, form } = $props();
</script>

<Head title="Save {data.project.title}" />

<section class="panel stack">
	<h2>Save to a collection</h2>
	<Problem problem={form?.problem} />
	{#if data.collections}<Collect slug={data.project.slug} collections={data.collections} />
	{:else}<p>Your collections cannot be loaded right now. Try again soon.</p>{/if}
</section>
