<script lang="ts">
	import Dependencies from '#lib/components/Dependencies.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';

	let { data } = $props();
</script>

<svelte:head><title>Dependencies of {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack">
	<h2>What it needs or works with</h2>
	{#if data.version?.dependencies.length}
		<p>As version {data.version.version_number} says.</p>
		<Dependencies items={data.version.dependencies} />
	{:else if data.version}
		<p class="panel">Version {data.version.version_number} needs no other project.</p>
	{:else}
		<p class="panel">No version has been published yet.</p>
	{/if}

	<h2>What uses it</h2>
	{#if data.users === null}
		<Notice><p>These projects cannot be loaded right now. Try again in a few minutes.</p></Notice>
	{:else if data.users.length}
		<ProjectList items={data.users} />
		<Pages next={data.next} />
	{:else}
		<p class="panel">No public project uses {data.project.title} yet.</p>
	{/if}
</section>

<style>
	section {
		gap: 1rem;
	}
	h2:not(:first-child) {
		margin-top: 1rem;
	}
</style>
