<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Cases from '#lib/components/Cases.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';

	let { data } = $props();
</script>

<Head title="Flagged versions" />

<section class="stack">
	{#if data.items.length}
		<div>
			<h2>Flagged versions</h2>
			<p class="muted">
				New versions of approved projects in which the scan found something. All others are published without
				you.
			</p>
		</div>
		<Cases items={data.items}>
			{#snippet state(item)}
				{#if item.warnings}
					<Badge tone="warn">{item.warnings} {item.warnings === 1 ? 'warning' : 'warnings'}</Badge>
				{:else}<Badge tone="ok">Scan found nothing</Badge>{/if}
			{/snippet}
		</Cases>
	{:else}
		<EmptyState title="No version is flagged">
			<p>When the scan finds something in a new version of an approved project, it waits here.</p>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</section>
