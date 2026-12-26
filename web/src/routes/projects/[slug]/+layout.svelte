<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import Band from '#lib/components/Band.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { formatCount, formatDate, loaderName, shorten, SIDES, TYPES } from '#lib/content.ts';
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
		<Band picture={data.icon} scene={data.scene} />
		<div class="head">
			<ProjectIcon icon={data.icon} type={p.type} />
			<div class="what">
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
					{#if data.fits?.gameVersions.length}
						<div>
							<dt class="visually-hidden">Runs on</dt>
							<dd><Icon name="check" />{shorten(data.fits.loaders.map(loaderName), 2)}</dd>
						</div>
					{/if}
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
		</div>
		<Tabs label="Project" {tabs} query={chosen} />
	</header>

	<div class="columns">
		<div class="page">{@render children()}</div>

		<aside class="panel" aria-label="About this project">
			{#if data.fits}
				<section>
					<h2>Minecraft</h2>
					{#if data.fits.gameVersions.length}
						<div class="chips">
							{#each data.fits.gameVersions as version (version)}
								<a
									class="button"
									href="{base}/download?game_version={version}"
									data-tip="Get it for {version}"
								>
									{version}
								</a>
							{/each}
						</div>
					{:else}<p class="muted">No version is out yet.</p>{/if}
				</section>
				{#if data.fits.loaders.length}
					<section>
						<h2>Loaders</h2>
						<div class="chips">
							{#each data.fits.loaders as loader (loader)}
								<a
									class="button"
									href="{base}/download?loader={loader}"
									data-tip="Get it for {loaderName(loader)}"
								>
									{loaderName(loader)}
								</a>
							{/each}
						</div>
					</section>
				{/if}
			{/if}
			<section>
				<h2>Details</h2>
				<dl>
					{#if data.fits?.side}
						<div>
							<dt>Runs on</dt>
							<dd>{SIDES[data.fits.side]}</dd>
						</div>
					{/if}
					<div>
						<dt>License</dt>
						<dd>{p.license}</dd>
					</div>
					<div>
						<dt>Updated</dt>
						<dd><time datetime={p.updated_at}>{formatDate(p.updated_at)}</time></dd>
					</div>
					<div>
						<dt>Created</dt>
						<dd><time datetime={p.created_at}>{formatDate(p.created_at)}</time></dd>
					</div>
				</dl>
			</section>
		</aside>
	</div>
</div>

<style>
	header {
		--band: clamp(7rem, 18cqw, 13rem);
		position: relative;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--surface);
		overflow-wrap: anywhere;
	}
	.head {
		--size: 6rem;
		position: relative;
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 1rem;
		padding: calc(var(--band) - 3rem) 1rem 1rem;
	}
	.head > :global(.project-icon) {
		view-transition-name: project-icon;
		border: 0;
		border-radius: 1.1rem;
		outline: 5px solid var(--surface);
	}
	.what {
		display: grid;
		gap: 0.6rem;
	}
	h1 + p {
		max-width: 44rem;
		color: var(--ink-2);
		font-size: 1.125rem;
	}
	.what dl,
	.authors {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem 1.25rem;
	}
	.what dd,
	.authors a {
		display: flex;
		align-items: center;
		gap: 0.45rem;
	}
	.authors {
		--face: 1.75rem;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
	.actions > .primary {
		flex: 1;
	}
	.more {
		width: 2.75rem;
		padding: 0;
	}
	/* The tabs stand on the lower edge of the panel. */
	header > :global(nav ul) {
		padding-inline: 0.25rem;
		border-top: 1px solid var(--line);
		border-bottom: 0;
	}
	.columns {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1.5rem;
	}
	.page {
		min-width: 0;
	}
	aside {
		display: grid;
		gap: 1.5rem;
		padding: 1.25rem;
	}
	aside h2 {
		margin-bottom: 0.6rem;
		font-size: 1rem;
		font-weight: 600;
		letter-spacing: 0;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.chips .button {
		min-height: 2rem;
		padding: 0 0.7rem;
		border-color: var(--line);
		border-radius: 0.5rem;
		font-size: var(--small);
		font-weight: 400;
	}
	aside dl div {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.35rem 0;
	}
	aside dt {
		color: var(--ink-2);
	}
	aside dd {
		text-align: end;
	}
	@media (min-width: 48rem) {
		.head {
			--size: 8rem;
			grid-template-columns: auto minmax(0, 1fr);
			column-gap: 1.5rem;
			padding: calc(var(--band) - 2.5rem) 1.5rem 1.5rem;
		}
		.what {
			/* Under the band, where the icon still stands in it. */
			margin-top: 3.5rem;
		}
		.actions {
			grid-column: 2;
		}
		.actions > .primary {
			flex: none;
		}
		header > :global(nav ul) {
			padding-inline: 0.75rem;
		}
	}
	/* Measured without the sidebar. */
	@container (min-width: 56rem) {
		.head {
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		.actions {
			grid-column: 3;
			align-self: start;
			margin-top: 3.5rem;
		}
	}
	@media (min-width: 64rem) {
		.columns {
			grid-template-columns: minmax(0, 1fr) 18rem;
		}
		aside {
			position: sticky;
			top: 5.5rem;
		}
	}
</style>
