<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';

	let { data } = $props();
</script>

<svelte:head><title>Library | ModKitsu</title></svelte:head>

<div class="stack">
	<div>
		<h1>Library</h1>
		<p>Projects you follow. New versions of them are announced in your inbox.</p>
	</div>
	{#if data.projects.length}<ProjectList items={data.projects} />{/if}
	{#if data.missing}
		<p class="muted">
			{data.missing === 1 ? 'One project' : `${data.missing} projects`} cannot be shown: hidden, deleted, or not
			loading right now.
		</p>
	{:else if !data.projects.length}
		<EmptyState title="You follow nothing yet">
			<p>Press Follow on a project, and it is kept here.</p>
			<a class="button primary" href="/search">Explore projects</a>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</div>
