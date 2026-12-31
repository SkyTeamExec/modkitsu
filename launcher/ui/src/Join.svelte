<script lang="ts">
	import type { components } from '#web/lib/api/schema.d.ts';
	import Play from './Play.svelte';
	// In place of web/src/lib/components/Join.svelte: here the game can reach a relay.
	let { server }: { server: components['schemas']['gameServer'] } = $props();
	let up = $derived(server.status === 'running');
</script>

<div class="row panel">
	<p>
		{#if up}Plays in an instance of its own, with the mods of the server.
		{:else}The server has to run before anybody can join.{/if}
	</p>
	<Play {server} running={up} />
</div>

<style>
	.panel {
		justify-content: space-between;
	}
	p {
		flex: 1;
	}
</style>
