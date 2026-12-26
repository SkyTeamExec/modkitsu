<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Cases from '#lib/components/Cases.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';

	let { data } = $props();
</script>

<Head title="New projects" />

<section class="stack">
	{#if data.items.length}
		<div>
			<h2>New projects</h2>
			<p class="muted">
				Nobody else sees these yet. Look at the project, try one version, then decide. The oldest is first.
			</p>
		</div>
		<Cases items={data.items}>
			{#snippet about(item)}
				<p>{item.summary}</p>
				{#if item.versions > 1}<p class="muted">{item.versions} versions wait together.</p>{/if}
			{/snippet}
			{#snippet state(item)}
				{#if item.warnings}
					<Badge tone="warn">{item.warnings} {item.warnings === 1 ? 'warning' : 'warnings'}</Badge>
				{:else}<Badge tone="ok">Scan found nothing</Badge>{/if}
			{/snippet}
		</Cases>
	{:else}
		<EmptyState title="No project is waiting">
			<p>A project comes here once, when its first version has been scanned.</p>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</section>
