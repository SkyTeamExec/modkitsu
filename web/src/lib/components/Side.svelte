<script lang="ts">
	import { SIDES } from '#lib/content.ts';
	import Icon from './Icon.svelte';
	// Where a version runs.
	let { side }: { side: keyof typeof SIDES } = $props();
</script>

<span><Icon name={side} />{SIDES[side]}</span>

<style>
	span {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
	}
</style>
