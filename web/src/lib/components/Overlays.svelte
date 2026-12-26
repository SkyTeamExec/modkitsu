<script lang="ts">
	import { onMount } from 'svelte';
	import { veil } from '#lib/popup.ts';
	import Confirm from './overlays/Confirm.svelte';
	import LinkMenu from './overlays/LinkMenu.svelte';
	import Tooltip from './overlays/Tooltip.svelte';
	import Validity from './overlays/Validity.svelte';

	onMount(() => {
		// It does not bubble.
		document.addEventListener('beforetoggle', veil, true);
		return () => document.removeEventListener('beforetoggle', veil, true);
	});
</script>

<!-- What a browser would otherwise show in a look of its own. Each listens to the whole page. -->
<Tooltip />
<Validity />
<Confirm />
<LinkMenu />
