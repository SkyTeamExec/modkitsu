<script lang="ts">
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, loaderName, newestFirst, shorten } from '#lib/content.ts';

	let { data } = $props();
	let base = $derived(`/projects/${data.project.slug}`);
</script>

<svelte:head><title>Versions of {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack">
	<h2 class="visually-hidden">Versions</h2>
	{#if data.versions.length}
		<Table
			caption="Versions"
			columns={['Version', 'Channel', 'Minecraft', 'Loaders', 'Published']}
			items={data.versions}
		>
			{#snippet row(v)}
				<td><a href="{base}/download?version={v.id}">{v.version_number}</a></td>
				<td><Badge tone={v.channel === 'release' ? 'ok' : 'warn'}>{v.channel}</Badge></td>
				<td>{shorten(newestFirst(v.game_versions), 3)}</td>
				<td>{v.loaders.map(loaderName).join(', ')}</td>
				<td>
					{#if v.published_at}<time datetime={v.published_at}>{formatDate(v.published_at)}</time>
					{:else}<Badge>{v.status.replaceAll('_', ' ')}</Badge>{/if}
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="No versions yet">
			<p>There is nothing to download until the team publishes one.</p>
		</EmptyState>
	{/if}
	{#if data.paged || data.next}
		<nav aria-label="Pages">
			{#if data.paged}<a class="button" href="{base}/versions">Newest versions</a>{/if}
			{#if data.next}<a class="button" rel="next" href="{base}/versions?cursor={data.next}">
					Older versions
				</a>{/if}
		</nav>
	{/if}
</section>

<style>
	nav {
		display: flex;
		gap: 0.5rem;
	}
</style>
