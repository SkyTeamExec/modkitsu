<script lang="ts">
	import { goto } from '$app/navigation';
	import { inLauncher } from '#lib/fleet.ts';
	import Icon from './Icon.svelte';
	// Opens the launcher, which prepares the game. In there launcher/ui/src/Play.svelte stands in place of this.
	type Props = { server: { id: string; code: string; online_mode: boolean }; running: boolean };
	let { server, running }: Props = $props();
</script>

<button
	class="primary needs-js"
	disabled={!running}
	onclick={() => inLauncher(server.code, () => goto('/launcher'))}
>
	<Icon name="play" filled />Play
</button>
