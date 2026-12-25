<script lang="ts">
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import { TYPES } from '#lib/content.ts';

	let { data, children } = $props();
	let p = $derived(data.project);
	let base = $derived(`/projects/${p.slug}`);
	// The version and loader chosen in search follow the visitor to the download.
	let chosen = $derived.by(() => {
		const pairs = ['game_version', 'loader']
			.map((name) => [name, page.url.searchParams.get(name) ?? ''])
			.filter(([, value]) => value);
		return pairs.length ? `?${new URLSearchParams(pairs)}` : '';
	});
	const tabs = [
		['', 'Description'],
		['/versions', 'Versions'],
		['/gallery', 'Gallery'],
		['/dependencies', 'Dependencies']
	];
</script>

<div class="stack">
	{#if p.visibility === 'hidden'}
		<Notice tone="bad"><p>Moderators have hidden this project. Only its team can see this page.</p></Notice>
	{:else if p.visibility === 'draft'}
		<Notice><p>This project is a draft. Only its team can see this page.</p></Notice>
	{/if}

	<header>
		<ProjectIcon icon={data.icon} type={p.type} />
		<div>
			<h1>{p.title}</h1>
			<p>{p.summary}</p>
			<p class="muted"><a href="/search?type={p.type}">{TYPES[p.type].one}</a></p>
		</div>
		{#if page.url.pathname !== `${base}/download`}
			<a class="button primary" href="{base}/download{chosen}"><Icon name="download" />Download</a>
		{/if}
	</header>

	<nav aria-label="Project">
		<ul>
			{#each tabs as [path, label] (path)}
				<li>
					<a
						href="{base}{path}{chosen}"
						aria-current={page.url.pathname === base + path ? 'page' : undefined}
						data-sveltekit-noscroll
					>
						{label}
					</a>
				</li>
			{/each}
		</ul>
	</nav>

	{@render children()}
</div>

<style>
	header {
		--size: 4.5rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: start;
		gap: 1rem;
		overflow-wrap: anywhere;
	}
	header div {
		display: grid;
		gap: 0.25rem;
	}
	header .button {
		grid-column: 1 / -1;
	}
	ul {
		display: flex;
		overflow-x: auto;
		padding: 0;
		border-bottom: 1px solid var(--line);
		list-style: none;
	}
	nav a {
		display: block;
		padding: 0.6rem 0.85rem;
		border-bottom: 3px solid transparent;
		color: var(--ink-2);
		text-decoration: none;
		white-space: nowrap;
	}
	nav a:hover {
		color: var(--ink);
	}
	nav a[aria-current] {
		border-color: var(--accent);
		color: var(--ink);
		font-weight: 500;
	}
	nav a:focus-visible {
		outline-offset: -3px;
	}
	@media (max-width: 30rem) {
		nav a {
			padding-inline: 0.55rem;
		}
	}
	@media (min-width: 48rem) {
		header {
			--size: 6rem;
			grid-template-columns: auto minmax(0, 1fr) auto;
			gap: 1.25rem;
		}
		header .button {
			grid-column: auto;
		}
	}
</style>
