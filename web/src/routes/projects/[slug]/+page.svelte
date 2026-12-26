<script lang="ts">
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import { formatDate, TYPES, type ProjectType } from '#lib/content.ts';

	let { data } = $props();
	let p = $derived(data.project);
</script>

<svelte:head>
	<title>{p.title} | ModKitsu</title>
	<meta name="description" content={p.summary} />
</svelte:head>

<div class="columns">
	<section>
		<h2 class="visually-hidden">Description</h2>
		{#if data.body}
			<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
			<div class="prose">{@html data.body}</div>
		{:else}
			<p class="muted">The team has not written a description yet.</p>
		{/if}
	</section>

	<aside class="stack">
		<section>
			<h2>Details</h2>
			<dl>
				<div>
					<dt>License</dt>
					<dd>{p.license}</dd>
				</div>
				<div>
					<dt>Created</dt>
					<dd><time datetime={p.created_at}>{formatDate(p.created_at)}</time></dd>
				</div>
				<div>
					<dt>Updated</dt>
					<dd><time datetime={p.updated_at}>{formatDate(p.updated_at)}</time></dd>
				</div>
			</dl>
		</section>
		{#if data.similar.length}
			<section>
				<h2>Similar projects</h2>
				<ul>
					{#each data.similar as item (item.id)}
						<li>
							<ProjectIcon icon={item.picture} type={item.type as ProjectType} />
							<div>
								<a class="title" href="/projects/{item.slug}">{item.title}</a>
								<p class="muted">{TYPES[item.type as ProjectType]?.one ?? item.type}</p>
							</div>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	</aside>
</div>

<style>
	.columns {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 2rem;
	}
	aside {
		gap: 2rem;
	}
	aside h2 {
		padding-bottom: 0.5rem;
		border-bottom: 1px solid var(--line);
		font-size: 1.125rem;
	}
	dl div {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.45rem 0;
		border-bottom: 1px solid var(--line);
	}
	dt {
		color: var(--ink-2);
	}
	dd {
		overflow-wrap: anywhere;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		--size: 2.5rem;
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.5rem 0;
		overflow-wrap: anywhere;
	}
	li p {
		font-size: var(--small);
	}
	@media (min-width: 64rem) {
		.columns {
			grid-template-columns: minmax(0, 1fr) 20rem;
			gap: 3rem;
		}
	}
</style>
