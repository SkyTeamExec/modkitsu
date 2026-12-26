<script lang="ts">
	import Dependencies from '#lib/components/Dependencies.svelte';

	let { data } = $props();
</script>

<svelte:head><title>Dependencies of {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack">
	<h2 class="visually-hidden">Dependencies</h2>
	{#if data.version?.dependencies.length}
		<p>What version {data.version.version_number} needs or works with.</p>
		<Dependencies items={data.version.dependencies} />
	{:else if data.version}
		<p class="panel">Version {data.version.version_number} needs no other project.</p>
	{:else}
		<p class="panel">No version has been published yet.</p>
	{/if}
</section>
