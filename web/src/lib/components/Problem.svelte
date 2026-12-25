<script lang="ts">
	import Notice from './Notice.svelte';
	// `fields` are the codes that a field of the form shows itself.
	let { problem, fields = [] }: { problem?: { code: string; detail: string }; fields?: string[] } = $props();
</script>

<!-- Always in the page: screen readers announce changes only in a region they know. -->
<div role="alert">
	{#if problem && !fields.includes(problem.code)}<Notice tone="bad"><p>{problem.detail}</p></Notice>{/if}
</div>

<style>
	/* No gap for what is not there. */
	div:empty {
		position: absolute;
	}
</style>
