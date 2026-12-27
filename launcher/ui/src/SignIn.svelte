<script lang="ts">
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import { enter } from './kit/pages.svelte.ts';
	import { app } from './state.svelte.ts';
	// Instead of a page that needs an account; `about` says what it would show.
	let { about }: { about: string } = $props();
</script>

{#if app.me === null}
	<EmptyState title="Sign in to ModKitsu">
		<p>{about}</p>
		<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
			{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
		</button>
	</EmptyState>
{/if}
