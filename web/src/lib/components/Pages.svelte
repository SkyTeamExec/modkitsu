<script lang="ts">
	import { page } from '$app/state';
	// `next` is the cursor of the next page, if there is one.
	let {
		next,
		first = 'First page',
		more = 'Next page'
	}: { next: string | null; first?: string; more?: string } = $props();
	let paged = $derived(page.url.searchParams.has('cursor'));
</script>

{#if paged || next}
	<nav class="row" aria-label="Pages">
		{#if paged}<a class="button" href={page.url.pathname}>{first}</a>{/if}
		{#if next}<a class="button" rel="next" href="{page.url.pathname}?cursor={next}">{more}</a>{/if}
	</nav>
{/if}
