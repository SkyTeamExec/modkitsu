<script lang="ts">
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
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
	let tabs: [string, string][] = $derived([
		[base, 'Description'],
		[`${base}/versions`, 'Versions'],
		[`${base}/gallery`, 'Gallery'],
		[`${base}/dependencies`, 'Dependencies']
	]);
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
			<p class="links">
				<a href="/search?type={p.type}">{TYPES[p.type].one}</a>
				{#if p.member_role}<a href="/dashboard/{p.slug}">Manage</a>{/if}
				{#if p.visibility === 'public' || p.visibility === 'unlisted'}<a href="{base}/report">Report</a>{/if}
			</p>
		</div>
		{#if page.url.pathname !== `${base}/download`}
			<a class="button primary" href="{base}/download{chosen}"><Icon name="download" />Download</a>
		{/if}
	</header>

	<Tabs label="Project" {tabs} query={chosen} />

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
	.links {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1rem;
	}
	header .button {
		grid-column: 1 / -1;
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
