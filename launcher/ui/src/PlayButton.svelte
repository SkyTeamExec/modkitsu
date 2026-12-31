<script lang="ts">
	import Icon from '#web/lib/components/Icon.svelte';
	import { api, type Instance } from './api.ts';
	import { app, play } from './state.svelte.ts';
	let { instance }: { instance: Instance } = $props();
	let on = $derived(instance.id in app.games);
	let waits = $derived(
		!!app.busy[`play ${instance.id}`] ||
			!!(instance.server && app.busy.join) ||
			app.job?.instance === instance.id
	);
</script>

{#if on}
	<button type="button" onclick={() => api.stopGame({ id: instance.id })} aria-label="Stop {instance.name}">
		<Icon name="stop" />Stop
	</button>
{:else}
	<button
		type="button"
		class="primary"
		disabled={waits}
		onclick={() => play(instance.id)}
		aria-label="Play {instance.name}"
	>
		<Icon name="play" filled />{waits ? 'Please wait' : 'Play'}
	</button>
{/if}
