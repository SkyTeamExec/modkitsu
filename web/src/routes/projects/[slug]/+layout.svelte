<script lang="ts">
	import { enhance } from '$app/forms';
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import Band from '#lib/components/Band.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Collect from '#lib/components/Collect.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import DownloadDialog from '#lib/components/DownloadDialog.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Side from '#lib/components/Side.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import Few from '#lib/components/Few.svelte';
	import { formatCount, formatDate, TYPES } from '#lib/content.ts';
	import { categoryName, loaderName } from '#lib/tags.ts';
	import { submit, takes } from '#lib/form.ts';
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
	// Where the visitor was before they looked at projects, with its filters. Whoever came straight
	// here, or has no scripts, gets the search for this type.
	let before = $state('');
	afterNavigate(({ from }) => {
		if (from?.route.id && !/^\/(projects|signin)\b/.test(from.route.id))
			before = from.url.pathname + from.url.search;
	});
	// The dialog, for whoever has scripts; the links lead to a page that does the same.
	let asking = $state(false);
	let wish = $state({ game: '', loader: '' });
	let offers = $derived(data.fits?.offers ?? []);
	function ask(e: MouseEvent, more: { game?: string; loader?: string } = {}) {
		if (!offers.length || !takes(e)) return;
		const query = page.url.searchParams;
		wish = { game: query.get('game_version') ?? '', loader: query.get('loader') ?? '', ...more };
		asking = true;
	}
	let installing = $state(false);
	// What the launcher can put into an instance.
	let installs = $derived(['mod', 'modpack', 'resourcepack', 'shader'].includes(p.type));
	let saving = $state(false);
	let saved = $derived(data.collections?.some((c) => c.has_project));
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
		<a class="button back" href={before || `/search?type=${p.type}`}><Icon name="left" />Back</a>
		<div class="head">
			<ProjectIcon icon={data.icon} type={p.type} />
			<div class="what">
				<h1>{p.title}</h1>
				<p>{p.summary}</p>
				{#if data.authors.length || data.organization}
					<p class="authors">
						<span class="muted">By</span>
						{#if data.organization}
							<a class="title" href="/organizations/{data.organization.slug}">
								<ProjectIcon icon={data.organization.icon} type="organization" />{data.organization.name}
							</a>
						{/if}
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
					{#if data.followers !== undefined}
						<div>
							<dt class="visually-hidden">Followers</dt>
							<dd>
								<Icon name="heart" />{formatCount(data.followers)}<span class="muted">
									{data.followers === 1 ? 'follower' : 'followers'}
								</span>
							</dd>
						</div>
					{/if}
					{#if data.fits?.gameVersions.length}
						<div>
							<dt class="visually-hidden">Runs on</dt>
							<dd><Loaders ids={data.fits.loaders} keep={2} /></dd>
						</div>
					{/if}
					{#if data.disclosures.length}
						<div>
							<dt class="visually-hidden">Content disclosures</dt>
							<dd>
								<Icon name="info" /><a href="#disclosures">
									{data.disclosures.map((d) => d.name).join(', ')}
								</a>
							</dd>
						</div>
					{/if}
				</dl>
			</div>
			<div class="actions">
				{#if data.open && !data.signedIn}
					<a class="button follow" href="/signin?next={encodeURIComponent(page.url.pathname)}">
						<Icon name="heart" />Follow
					</a>
					<a
						class="button save"
						href="/signin?next={encodeURIComponent(`${base}/save`)}"
						aria-label="Save to a collection"
						data-tip="Save to a collection"
					>
						<Icon name="bookmark" />
					</a>
				{:else if data.following !== undefined}
					<form method="POST" action="{base}/follow" {@attach enhance(submit())}>
						<input type="hidden" name="back" value={page.url.pathname + page.url.search} />
						<button class="follow" name="follow" value={data.following ? '' : '1'}>
							<Icon name="heart" filled={data.following} />{data.following ? 'Unfollow' : 'Follow'}
						</button>
					</form>
				{/if}
				{#if data.collections && page.url.pathname !== `${base}/save`}
					<a
						class="button save"
						href="{base}/save"
						aria-label="Save to a collection"
						data-tip={saved ? 'In your collections' : 'Save to a collection'}
						onclick={(e) => takes(e) && (saving = true)}
					>
						<Icon name="bookmark" filled={saved} />
					</a>
				{/if}
				{#if page.url.pathname !== `${base}/download`}
					<a class="button primary" href="{base}/download{chosen}" onclick={ask}>
						<Icon name="download" />Download
					</a>
				{/if}
				{#if data.open && installs}
					<button type="button" class="needs-js" onclick={() => (installing = true)}>
						<Icon name="play" />Install
					</button>
				{/if}
				<button type="button" class="needs-js more" popovertarget="more" aria-label="More" data-tip="More">
					<Icon name="more" />
				</button>
				<div id="more" popover="auto" class="pop menu" ontoggle={menu}>
					<Copy text={page.url.origin + base} what="Link" label="Copy link" />
					<Copy text={p.id} what="ID" label="Copy ID" />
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
			{#if data.disclosures.length}
				<section id="disclosures">
					<h2>Content disclosures</h2>
					<ul class="says">
						{#each data.disclosures as d (d.id)}
							<li>
								<Icon name="info" />
								<div>
									<h3>{d.name}</h3>
									<p>{d.note || d.about}</p>
								</div>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
			{#if data.fits?.needs.length}
				<section>
					<h2>Needs</h2>
					<ul class="says">
						{#each data.fits.needs as need, n (n)}
							<li>
								<Icon name="link" />
								{#if need.project_slug}<a class="title" href="/projects/{need.project_slug}{chosen}">
										{need.project_title}
									</a>
								{:else}<span class="muted">A project that is not public</span>{/if}
							</li>
						{/each}
					</ul>
				</section>
			{/if}
			{#if data.fits}
				<section>
					<h2>Minecraft</h2>
					{#if data.fits.gameVersions.length}
						<div class="chips">
							<Few items={data.fits.gameVersions} keep={8} label="Minecraft versions" key={(v) => v}>
								{#snippet each(version)}
									<a
										class="button"
										href="{base}/download?game_version={version}"
										onclick={(e) => ask(e, { game: version })}
										data-tip="Get it for {version}"
									>
										{version}
									</a>
								{/snippet}
							</Few>
						</div>
					{:else}<p class="muted">No version is out yet.</p>{/if}
				</section>
				{#if data.fits.loaders.length}
					<section>
						<h2>Loaders</h2>
						<div class="chips">
							<Few items={data.fits.loaders} keep={6} label="loaders" key={(v) => v}>
								{#snippet each(loader)}
									<a
										class="button"
										href="{base}/download?loader={loader}"
										onclick={(e) => ask(e, { loader })}
										data-tip="Get it for {loaderName(loader)}"
									>
										<Loaders ids={[loader]} />
									</a>
								{/snippet}
							</Few>
						</div>
					</section>
				{/if}
			{/if}
			{#if p.categories.length}
				<section>
					<h2>Categories</h2>
					<div class="chips">
						<Few items={p.categories} keep={6} label="categories" key={(v) => v}>
							{#snippet each(category)}
								<a class="button" href="/search?type={p.type}&category={category}">
									{categoryName(category)}
								</a>
							{/snippet}
						</Few>
					</div>
				</section>
			{/if}
			<section>
				<h2>Details</h2>
				<dl>
					{#if data.fits?.side}
						<div>
							<dt>Runs on</dt>
							<dd><Side side={data.fits.side} /></dd>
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

{#if data.collections}
	<Dialog bind:open={saving} title="Save to a collection">
		<Collect slug={p.slug} collections={data.collections} />
	</Dialog>
{/if}
{#if offers.length}
	<DownloadDialog bind:open={asking} project={p} {offers} game={wish.game} loader={wish.loader} />
{/if}

<div class="install">
	<Dialog bind:open={installing} title="Install {p.title}">
		<div class="stack">
			<p>The ModKitsu Launcher opens this page, and puts it into the instance you choose.</p>
			<!-- Whoever has no launcher sees nothing happen, so the way to get it stands beside. -->
			<div class="answers">
				<a class="button" href="/launcher">Get the launcher</a>
				<a class="button primary" href="modkitsu://project/{p.slug}" onclick={() => (installing = false)}>
					Open in the launcher
				</a>
			</div>
		</div>
	</Dialog>
</div>

<style>
	.install {
		display: contents;
		--dialog: 30rem;
	}
	header {
		--band: clamp(7rem, 18cqw, 13rem);
		position: relative;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	/* On the picture, where the page begins. */
	.back {
		position: absolute;
		z-index: 1;
		top: 0.75rem;
		left: 0.75rem;
		box-shadow: var(--shadow);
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
		--size: 1.75rem;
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
	.more,
	.save {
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
		display: grid;
	}
	.says {
		display: grid;
		gap: 0.75rem;
		padding: 0;
		list-style: none;
		overflow-wrap: anywhere;
	}
	.says li {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 0.6rem;
	}
	.says li > :global(svg) {
		margin-top: 0.3rem;
		color: var(--ink-2);
	}
	h3 {
		font-size: 1rem;
		font-weight: 500;
		letter-spacing: 0;
	}
	.says p {
		color: var(--ink-2);
		font-size: var(--small);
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
	@media (max-width: 47.99rem) {
		/* The name stands beside the icon, and all buttons on one line. */
		.head {
			--size: 5rem;
			grid-template-columns: auto minmax(0, 1fr);
			gap: 0.75rem 1rem;
			padding-top: calc(var(--band) - 2.25rem);
		}
		.what {
			display: contents;
		}
		h1 {
			align-self: end;
			min-height: 2.5rem;
			margin-top: 2.75rem;
			font-size: 1.625rem;
		}
		h1 ~ *,
		.actions {
			grid-column: 1 / -1;
		}
		.actions {
			gap: 0.4rem;
		}
		.follow > :global(svg),
		.actions > .primary > :global(svg) {
			display: none;
		}
		.authors {
			column-gap: 0.9rem;
		}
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
