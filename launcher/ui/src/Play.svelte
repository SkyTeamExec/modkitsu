<script lang="ts">
	import Icon from '#web/lib/components/Icon.svelte';
	import { api } from './api.ts';
	import { app, joinServer, reload } from './state.svelte.ts';
	// In place of web/src/lib/components/Play.svelte: here the game itself is started.
	type Props = { server: { id: string; code: string; online_mode: boolean }; running: boolean };
	let { server, running }: Props = $props();
	$effect(() => {
		if (!app.instances) reload().catch((cause) => console.warn(cause));
	});
	let instance = $derived(app.instances?.find((i) => i.server?.id === server.id));
	let on = $derived(!!instance && instance.id in app.games);
	let waits = $derived(!!app.busy.join || !!app.job);
</script>

{#if on && instance}
	{const { id } = $derived(instance)}
	<button type="button" onclick={() => api.stopGame({ id })}><Icon name="stop" />Stop</button>
{:else}
	<button
		type="button"
		class="primary"
		disabled={!running || waits}
		onclick={() => joinServer({ code: server.code, microsoft: server.online_mode })}
	>
		<Icon name="play" filled />{waits ? 'Please wait' : 'Play'}
	</button>
{/if}
