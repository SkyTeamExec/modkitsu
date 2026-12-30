<script lang="ts">
	import type { components } from '#lib/api/schema.d.ts';
	// Only in the launcher can the game reach a relay, so it has a button in place of this:
	// launcher/ui/src/Join.svelte.
	let { server }: { server: components['schemas']['gameServer'] } = $props();
</script>

<p class="panel">
	To play here, open {server.name} in the <a href="/launcher">ModKitsu launcher</a> under Servers and press Join.
	It has no address that works without the launcher.
</p>
