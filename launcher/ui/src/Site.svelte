<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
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
	{:else}<p class="panel" role="status">Loading…</p>{/if}
</div>
{#if waiting()}<div class="waits" aria-hidden="true"></div>{/if}

<style>
	.site {
		--gutter: 1.5rem;
	}
	.way {
		margin-bottom: 0.75rem;
	}
	/* The launcher has a way back on every page. */
	.site :global(.button.back) {
		display: none;
	}
	.waits {
		position: fixed;
		z-index: 5;
		top: 0;
		left: 0;
		width: 100%;
		height: 3px;
		background: var(--accent);
		transform-origin: left;
		/* Most pages are there before it is seen. */
		animation: waits 8s 0.25s cubic-bezier(0.1, 0.7, 0.2, 1) both;
	}
	@keyframes waits {
		from {
			transform: scaleX(0);
		}
		to {
			transform: scaleX(0.9);
		}
	}
</style>
