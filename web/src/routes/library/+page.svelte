<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';

	let { data } = $props();
</script>

<Head title="Projects you follow" />

<div class="stack">
	<p>New versions of the projects you follow are announced in your inbox.</p>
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
