<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { formatCount, TYPES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { menu } from '#lib/popup.ts';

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
		[`${base}/dependencies`, 'Dependencies'],
		...(data.open ? ([[`${base}/comments`, 'Comments']] as [string, string][]) : [])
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
			{#if data.authors.length}
				<p class="authors">
					<span class="muted">By</span>
					{#each data.authors as person (person.id)}
						<a class="title" href="/users/{person.username}">
							<Avatar name={person.name} src={person.avatar_url} />{person.name}
						</a>
					{/each}
				</p>
			{/if}
			<dl>
				<div>
					<dt class="visually-hidden">Type</dt>
					<dd><Icon name={p.type} />{TYPES[p.type].one}</dd>
				</div>
				<div>
					<dt class="visually-hidden">Downloads</dt>
					<dd><Icon name="download" />{formatCount(p.downloads)}</dd>
				</div>
			</dl>
		</div>
		<div class="actions">
			{#if data.open && !data.signedIn}
				<a class="button" href="/signin?next={encodeURIComponent(page.url.pathname)}">
					<Icon name="library" />Follow
				</a>
			{:else if data.following !== undefined}
				<form method="POST" action="{base}/follow" {@attach enhance(submit())}>
					<input type="hidden" name="back" value={page.url.pathname + page.url.search} />
					<button name="follow" value={data.following ? '' : '1'}>
						<Icon name={data.following ? 'check' : 'library'} />{data.following ? 'Unfollow' : 'Follow'}
					</button>
				</form>
			{/if}
			{#if page.url.pathname !== `${base}/download`}
				<a class="button primary" href="{base}/download{chosen}"><Icon name="download" />Download</a>
			{/if}
			<button type="button" class="needs-js more" popovertarget="more" aria-label="More" data-tip="More">
				<Icon name="more" />
			</button>
			<div id="more" popover="auto" class="pop menu" ontoggle={menu}>
				<Copy text={page.url.origin + base} what="Link" label="Copy link" />
				{#if p.member_role}
					<a class="button" href="/dashboard/{p.slug}"><Icon name="settings" />Manage</a>
				{/if}
				{#if data.open}<a class="button" href="{base}/report"><Icon name="flag" />Report</a>{/if}
			</div>
			<noscript>
				{#if p.member_role}<a class="button" href="/dashboard/{p.slug}">Manage</a>{/if}
				{#if data.open}<a class="button" href="{base}/report">Report</a>{/if}
			</noscript>
		</div>
	</header>

	<Tabs label="Project" {tabs} query={chosen} />

	{@render children()}
</div>

<style>
	header {
		--size: 5rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: start;
		gap: 1rem;
		overflow-wrap: anywhere;
	}
	header > div:not(.actions) {
		display: grid;
		gap: 0.5rem;
	}
	header h1 + p {
		max-width: 44rem;
		color: var(--ink-2);
		font-size: 1.125rem;
	}
	header > :global(.project-icon) {
		view-transition-name: project-icon;
	}
	header dl,
	.authors {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem 1.1rem;
	}
	dd,
	.authors a {
		display: flex;
		align-items: center;
		gap: 0.45rem;
	}
	.authors {
		--face: 1.75rem;
	}
	.more {
		width: 2.75rem;
		padding: 0;
	}
	.actions {
		grid-column: 1 / -1;
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.5rem;
	}
	.actions > a:last-child {
		flex: 1;
	}
	@media (min-width: 48rem) {
		header {
			--size: 7rem;
			grid-template-columns: auto minmax(0, 1fr) auto;
			gap: 1.75rem;
		}
		.actions {
			grid-column: auto;
		}
	}
</style>
