<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { LEGAL } from '#lib/legal.ts';
	import Draft from './Draft.svelte';
</script>

<Head title="Legal" />

<div class="stack">
	<h1>Legal</h1>
	<Draft />
	<ul>
		{#each Object.entries(LEGAL) as [doc, { title, about }] (doc)}
			<li class="panel">
				<h2><a href="/legal/{doc}">{title}</a></h2>
				<p>{about}</p>
			</li>
		{/each}
	</ul>
</div>

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(18rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		align-content: start;
		gap: 0.4rem;
		transition: border-color 0.15s;
	}
	li:hover {
		border-color: var(--line-strong);
	}
	h2 {
		font-size: 1.125rem;
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	/* The whole panel leads there. */
	a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: var(--radius-lg);
	}
	a:focus-visible {
		outline: none;
	}
	a:focus-visible::after {
		outline: var(--focus);
		outline-offset: 2px;
	}
</style>
