<script lang="ts">
	import { page } from '$app/state';
	import { LEGAL } from '#lib/legal.ts';

	let { children } = $props();
	const texts = Object.entries(LEGAL);
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

{#if page.params.doc}
	<div class="page">
		<div class="stack">{@render children()}</div>
		<nav class="panel" aria-label="Legal">
			<ul>
				{#each texts as [doc, { title }] (doc)}
					<li>
						<a href="/legal/{doc}" aria-current={page.params.doc === doc ? 'page' : undefined}>{title}</a>
					</li>
				{/each}
			</ul>
		</nav>
	</div>
{:else}
	{@render children()}
{/if}

<style>
	.page {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1.5rem;
	}
	nav {
		padding: 0.4rem;
		border-radius: 1.1rem;
	}
	ul {
		display: grid;
		gap: 0.15rem;
		padding: 0;
		list-style: none;
	}
	a {
		display: flex;
		align-items: center;
		min-height: 2.75rem;
		padding: 0 0.85rem;
		border-radius: 0.8rem;
		color: var(--ink-2);
		text-decoration: none;
	}
	a:hover {
		color: var(--ink);
	}
	a[aria-current] {
		background: var(--hover);
		color: var(--ink);
		font-weight: 500;
	}
	@media (forced-colors: active) {
		a[aria-current] {
			text-decoration: underline;
		}
	}
	@container (min-width: 56rem) {
		.page {
			grid-template-columns: minmax(0, 46rem) 14rem;
		}
		nav {
			position: sticky;
			top: 5.5rem;
		}
	}
</style>
