<script lang="ts">
	import Confirm from './overlays/Confirm.svelte';
	import LinkMenu from './overlays/LinkMenu.svelte';
	import Tooltip from './overlays/Tooltip.svelte';
	import Validity from './overlays/Validity.svelte';
</script>

<!-- What a browser would otherwise show in a look of its own. Each listens to the whole page. -->
<Tooltip />
<Validity />
<Confirm />
<LinkMenu />
