<script lang="ts">
	import CollectionForm from '#lib/components/CollectionForm.svelte';
	import Collections from '#lib/components/Collections.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { takes } from '#lib/form.ts';

	let { data, form } = $props();
	// Without scripts the address opens it, and a refused form.
	let open = $derived(data.asked || !!form?.problem);
</script>

<Head title="Your collections" />

{#snippet make()}
	<a class="button primary" href="?new" onclick={(e) => takes(e) && (open = true)}>
		<Icon name="plus" />New collection
	</a>
{/snippet}

<div class="stack">
	{#if !data.collections}
		<p>Your collections cannot be loaded right now. Try again soon.</p>
	{:else if data.collections.length}
		<div class="top">
			<p>Projects you keep together. Share one with its link, or show it on your profile.</p>
			{@render make()}
		</div>
		<h2 class="visually-hidden">Your collections</h2>
		<Collections items={data.collections} own />
	{:else}
		<EmptyState title="Keep projects together">
			<p>Collect what belongs to a server or a modpack, and share it with one link.</p>
			{@render make()}
		</EmptyState>
	{/if}
</div>

<Dialog bind:open title="New collection">
	<CollectionForm
		action="/library/collections"
		values={form?.values}
		problem={form?.problem}
		done="Collection created"
		cancel="/library/collections"
		oncancel={(e) => takes(e) && (open = false)}
	/>
</Dialog>

<style>
	.top {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	div :global(dialog) {
		--dialog: 34rem;
	}
</style>
