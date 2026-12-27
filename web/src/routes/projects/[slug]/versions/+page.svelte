<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, newestFirst, shorten } from '#lib/content.ts';

	let { data } = $props();
	let base = $derived(`/projects/${data.project.slug}`);
</script>

<Head
	title="Versions of {data.project.title}"
	about="Every version of {data.project.title}, with its files, changelog, Minecraft versions and loaders."
	index={data.project.visibility === 'public'}
	image={data.card}
/>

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
				<td data-label="Channel">
					<Badge tone={v.channel === 'release' ? 'ok' : 'warn'}>{v.channel}</Badge>
				</td>
				<td data-label="Minecraft">{shorten(newestFirst(v.game_versions), 3)}</td>
				<td data-label="Loaders"><Loaders ids={v.loaders} /></td>
				<td data-label="Published">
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
	<Pages next={data.next} />
</section>
