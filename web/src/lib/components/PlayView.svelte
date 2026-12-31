<script lang="ts" module>
	const siteName = (source: string) =>
		({ modkitsu: 'ModKitsu', modrinth: 'Modrinth', curseforge: 'CurseForge' })[source] ?? source;
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { components } from '#lib/api/schema.d.ts';
	import { now } from '#lib/beats.svelte.ts';
	import { size, software } from '#lib/fleet.ts';
	import { place, siteOf, uptime, type Played } from '#lib/play.ts';
	import Avatar from './Avatar.svelte';
	import Flag from './Flag.svelte';
	import Icon from './Icon.svelte';
	import Notice from './Notice.svelte';
	import PlayerFace from './PlayerFace.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	import ServerArt from './ServerArt.svelte';
	import type { Picture } from '#lib/shapes.ts';

	// The page of a server for whoever wants to play there, on the web and in the launcher.
	type Mod = components['schemas']['ServerMod'] & { picture: Picture | null };
	type Props = {
		page: Played;
		owner: { username: string; avatar_url: string } | null;
		/** Undefined while they are read; null if the server's machine did not answer. */
		mods?: Mod[] | null;
		site?: string;
		actions: Snippet;
		back?: Snippet;
	};
	let { page, owner, mods, site = '', actions, back }: Props = $props();
	let p = $derived(now(page));
	const at = (path: string) => path && site + path;
	let unknown = $derived(mods?.filter((m) => !m.source).length ?? 0);
	let modded = $derived(['fabric', 'quilt', 'forge', 'neoforge'].includes(p.loader));
</script>

<header>
	<div class="band"><ServerArt kind="banner" id={p.id} name={p.title} src={at(p.banner)} /></div>
	{#if back}<div class="back">{@render back()}</div>{/if}
	<div class="head">
		<div class="icon"><ServerArt kind="icon" id={p.id} name={p.title} src={at(p.icon)} /></div>
		<div class="what">
			<h1>{p.title}</h1>
			<p class="facts">
				<span class={['state', { on: p.running }]}>
					{p.running ? 'Online' : 'Offline'}
				</span>
				<span>{software(p)}</span>
				{#if !p.public}<span><Icon name="lock" />Private</span>{/if}
			</p>
		</div>
		<div class="actions">{@render actions()}</div>
	</div>
</header>

<div class="columns">
	<div class="stack main">
		{#if p.hidden}
			<Notice tone="bad"><p>An administrator took this server off the public list.</p></Notice>
		{/if}
		{#if !p.may_join}
			<Notice>
				<p>
					Only invited players can join this server. Ask its owner to add you as a player by your ModKitsu
					user name{#if p.discord}, for example on <a href={p.discord} rel="nofollow noopener">
							its Discord
						</a>{/if}.
				</p>
			</Notice>
		{/if}
		{#if p.description}<section class="panel">
				<h2>About</h2>
				<p class="about">{p.description}</p>
			</section>{/if}

		<section class="panel">
			<h2>Players <span class="muted">{p.players}</span></h2>
			{#if p.player_names.length}
				<ul class="people">
					{#each p.player_names as name (name)}
						<li><PlayerFace {name} {site} microsoft={p.online_mode} />{name}</li>
					{/each}
				</ul>
				{#if p.players > p.player_names.length}
					<p class="muted">And {p.players - p.player_names.length} more</p>
				{/if}
			{:else}
				<p class="muted">
					{p.players
						? 'This server does not say who they are.'
						: p.running
							? 'Nobody is playing right now.'
							: 'The server is not running.'}
				</p>
			{/if}
		</section>

		{#if modded}
			<section class="panel">
				<h2>
					Mods {#if mods}<span class="muted">{mods.length}</span>{/if}
				</h2>
				{#if mods === undefined}
					<p class="muted" role="status">Reading the mods of the server…</p>
				{:else if mods === null}
					<p class="muted">The mods cannot be read right now, because the server's machine is away.</p>
				{:else}
					{#if unknown}
						<Notice tone="warn">
							<p>
								{unknown === 1 ? 'One file is' : `${unknown} files are`} not known to ModKitsu, Modrinth or CurseForge.
								The launcher asks you before it downloads {unknown === 1 ? 'it' : 'them'}.
							</p>
						</Notice>
					{/if}
					<ul class="mods">
						{#each mods as m (m.file)}
							<li>
								<ProjectIcon icon={m.picture} type="mod" />
								<span class="mod">
									<strong>{m.title || m.file}</strong>
									<span class="muted">
										{#if m.source}{siteName(m.source)}{m.version && `, ${m.version}`}{:else}Not recognised, {size(
												m.size
											)}{/if}{#if m.client_side === 'unsupported'}, only for the server{/if}
									</span>
								</span>
							</li>
						{:else}
							<li class="muted">This server has no mods yet.</li>
						{/each}
					</ul>
				{/if}
			</section>
		{/if}
	</div>

	<aside class="stack">
		<section class="panel">
			<h2>Details</h2>
			<dl>
				<div>
					<dt>Address</dt>
					<dd>
						{#if p.relay}Through the relay{:else if p.address}<code>{p.address}</code>{:else}For its players
							only{/if}
					</dd>
				</div>
				<div>
					<dt>Accounts</dt>
					<dd>{p.online_mode ? 'Microsoft only' : 'ModKitsu and Microsoft'}</dd>
				</div>
				<div>
					<dt>Running for</dt>
					<dd>{p.running ? uptime(p.since) || 'Not known' : 'Not running'}</dd>
				</div>
				<div>
					<dt>Location</dt>
					<dd class="with"><Flag code={p.country} />{place(p)}</dd>
				</div>
				{#if owner}
					<div>
						<dt>Owner</dt>
						<dd class="with">
							<Avatar name={owner.username} src={at(owner.avatar_url)} />
							<a href="{site}/users/{owner.username}">{owner.username}</a>
						</dd>
					</div>
				{/if}
			</dl>
		</section>
		{#if p.discord || p.website || p.links.length}
			<section class="panel">
				<h2>Community</h2>
				{#if p.discord}
					<a class="button discord" href={p.discord} rel="nofollow noopener">
						<Icon name="people" />Join the Discord
					</a>
				{/if}
				<ul class="links">
					{#each [p.website, ...p.links].filter(Boolean) as url (url)}
						<li>
							<a href={url} rel="nofollow noopener">
								<Icon name="link" />{url === p.website ? 'Website' : siteOf(url)}
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	</aside>
</div>

<style>
	section {
		display: grid;
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	header {
		--band: clamp(9rem, 22cqw, 15rem);
		position: relative;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	.band {
		height: var(--band);
	}
	.back {
		position: absolute;
		top: 0.75rem;
		left: 0.75rem;
	}
	.head {
		--size: 5rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: end;
		gap: 0.75rem 1.25rem;
		padding: 0 1.25rem 1.25rem;
	}
	.icon {
		position: relative;
		margin-top: -2rem;
		border-radius: calc(var(--size) / 5.5);
		outline: 5px solid var(--surface);
	}
	h1 {
		font-size: 1.625rem;
	}
	.what {
		padding-top: 0.75rem;
	}
	.facts,
	.facts span,
	.with,
	.actions,
	.people,
	.people li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
	.facts {
		gap: 0.25rem 1.1rem;
		color: var(--ink-2);
	}
	.state::before {
		content: '';
		width: 0.6rem;
		height: 0.6rem;
		border-radius: 50%;
		background: var(--line-strong);
	}
	.state.on::before {
		background: var(--ok);
	}
	.actions {
		grid-column: 1 / -1;
	}
	.columns {
		display: grid;
		gap: 1.25rem;
		align-items: start;
		margin-top: 1.25rem;
	}
	.main {
		min-width: 0;
	}
	h2 .muted {
		font-weight: 400;
	}
	.about {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	.people {
		gap: 0.6rem 1.25rem;
	}
	.mods {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr));
		gap: 0.75rem 1.25rem;
	}
	.mods li {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-width: 0;
	}
	.mod {
		display: grid;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.mod .muted {
		font-size: var(--small);
	}
	dl {
		display: grid;
		gap: 0.6rem;
	}
	dl div {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.15rem 1rem;
	}
	dt {
		color: var(--ink-2);
	}
	dd {
		overflow-wrap: anywhere;
	}
	dl .with {
		--face: 1.75rem;
	}
	.discord {
		justify-self: start;
	}
	.links {
		display: grid;
		gap: 0.5rem;
	}
	.links a {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		overflow-wrap: anywhere;
	}
	@container (min-width: 52rem) {
		.head {
			--size: 6.5rem;
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		.actions {
			grid-column: 3;
		}
		.columns {
			grid-template-columns: minmax(0, 1fr) 20rem;
		}
	}
</style>
