<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Loading from '#web/lib/components/Loading.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { send } from './kit/forms.ts';
	import { fill, forget, shown, waiting, type SiteView } from './kit/pages.svelte.ts';
	import SignIn from './SignIn.svelte';
	import { app, back } from './state.svelte.ts';
	// Shows a page of web/ in its layouts, as SvelteKit would.
	let { view }: { view: SiteView } = $props();
	// Also when somebody comes back to it, as it may have changed.
	$effect(() => {
		const now = view;
		untrack(() => void fill(now));
	});
	onDestroy(forget);
	let now = $derived(shown());
</script>

{#snippet layer(n: number)}
	{const { part: Part, data } = $derived(now!.parts[n]!)}
	{#if n + 1 < now!.parts.length}
		<Part {data} params={now!.params}>{@render layer(n + 1)}</Part>
	{:else}<Part {data} form={now!.form} params={now!.params} />{/if}
{/snippet}

<!-- Forms that nothing enhances are sent from here too: no form may leave the launcher. -->
<div class="site" aria-busy={waiting()} onsubmit={(e) => e.defaultPrevented || void send(e)}>
	{#if app.views.length > 1}
		<div class="way">
			<button type="button" class="quiet" onclick={back}><Icon name="back" />Back</button>
		</div>
	{/if}
	{#if now?.parts.length}{@render layer(0)}
	{:else if now?.status === 401}<SignIn about="This page is about your own account." />
	{:else if now?.status === 404}
		<EmptyState title="This page is not here">
			<p>The project, person or list was renamed, hidden or deleted.</p>
		</EmptyState>
	{:else if now}
		<EmptyState title="This page could not be loaded">
			<p>
				{now.status === 429
					? 'You are going faster than ModKitsu allows. Wait a minute.'
					: 'Check your connection. ModKitsu may also be down for a moment.'}
			</p>
			<button type="button" class="primary" disabled={waiting()} onclick={() => fill(view)}>Try again</button>
		</EmptyState>
	{:else}<Loading />{/if}
</div>

<style>
	.site {
		--gutter: 1.5rem;
	}
	.way {
		margin-bottom: 0.75rem;
	}
	/* The launcher has a way back on every page. What has a list of its own leads there instead. */
	.site :global(a.back:not([data-back])),
	.site:has(:global([data-back])) .way {
		display: none;
	}
</style>
