<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { DOCS } from '#lib/docs.ts';

	const groups = Object.entries(Object.groupBy(Object.entries(DOCS), ([, doc]) => doc.group));
</script>

<Head
	title="Documentation"
	about="Run ModKitsu yourself, work on it, or build on it: guides for operators and developers."
/>

<div class="stack">
	<h1>Documentation</h1>
	<p class="muted">
		For whoever runs, changes or builds on ModKitsu. Looking for help with the site? See <a href="/help">
			Help
		</a>. The public API is under <a href="/developers">Developers</a>.
	</p>
	<div class="groups">
		{#each groups as [group, docs] (group)}
			<section class="panel">
				<h2>{group}</h2>
				<ul>
					{#each docs ?? [] as [name, { title }] (name)}
						<li><a href="/docs/{name}">{title}</a></li>
					{/each}
				</ul>
			</section>
		{/each}
	</div>
</div>

<style>
	.groups {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(15rem, 1fr));
		gap: 0.9rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li a {
		display: flex;
		align-items: center;
		min-height: 2.5rem;
	}
</style>
