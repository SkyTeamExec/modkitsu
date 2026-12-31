<script lang="ts" module>
	const siteName = (source: string) =>
		({ modkitsu: 'ModKitsu', modrinth: 'Modrinth', curseforge: 'CurseForge' })[source] ?? source;
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { components } from '#lib/api/schema.d.ts';
	import { now } from '#lib/beats.svelte.ts';
	import { size, software } from '#lib/fleet.ts';
	import { crowd, place, siteOf, uptime, type Played } from '#lib/play.ts';
	import Avatar from './Avatar.svelte';
	import Flag from './Flag.svelte';
	import Icon from './Icon.svelte';
	import Notice from './Notice.svelte';
	import Players from './Players.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	import Roll from './Roll.svelte';
	import ServerArt from './ServerArt.svelte';
	import type { Picture } from '#lib/shapes.ts';

	// The page of a server for whoever wants to play there, on the web and in the launcher.
	type Mod = components['schemas']['ServerMod'] & { picture: Picture | null };
	type Props = {
		page: Played;
		owner: { username: string; avatar_url: string } | null;
		/** Undefined while they are read; null if the server's machine did not answer. */
		mods?: Mod[] | null;
		actions: Snippet;
		back?: Snippet;
	};
	let { page, owner, mods, actions, back }: Props = $props();
	let p = $derived(now(page));
	let unknown = $derived(mods?.filter((m) => !m.source).length ?? 0);
	const gets = (m: Mod) => m.client_side !== 'unsupported';
	/** Those that whoever joins gets come first. */
	let sorted = $derived([...(mods ?? [])].sort((a, b) => Number(gets(b)) - Number(gets(a))));
	let yours = $derived(sorted.filter(gets).length);
	let parts = $derived(
		[
			{ label: 'All', has: () => true },
			{ label: 'For your game', has: gets },
			{ label: 'Only on the server', has: (m: Mod) => !gets(m) },
			{ label: 'Only for players', has: (m: Mod) => m.client_only },
			{ label: 'Not recognised', has: (m: Mod) => !m.source }
		].filter((part) => sorted.some(part.has))
	);
	/** More than what is read in one look. */
	let long = $derived(p.description.length > 900 || p.description.split('\n').length > 12);
	let whole = $state(false);
	let modded = $derived(['fabric', 'quilt', 'forge', 'neoforge'].includes(p.loader));
</script>

<header>
	<div class="band"><ServerArt kind="banner" id={p.id} name={p.title} src={p.banner} /></div>
	{#if back}<div class="back">{@render back()}</div>{/if}
	<div class="head">
		<div class="icon"><ServerArt kind="icon" id={p.id} name={p.title} src={p.icon} /></div>
		<div class="what">
			<h1>{p.title}</h1>
			<p class="facts">
				<span class={['state', { on: p.running }]}>
					{p.running ? 'Online' : 'Offline'}
				</span>
				<span>{software(p)}</span>
				<span><Icon name="people" />{crowd(p)}<span class="visually-hidden"> players</span></span>
				{#if p.country || p.location}<span><Flag code={p.country} />{place(p)}</span>{/if}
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
				<p role="status">
					{#if p.asked === 'pending'}
						You asked to join. You get a notification when the owner lets you in.
					{:else if p.asked === 'declined'}
						The owner said no. You can ask again a week after that.
					{:else if p.asked === 'invited'}
						You are invited to this server. Accept the invitation to join.
					{:else}
						This server is private. Ask to join, and its owner decides{#if p.discord}, or talk to them on <a
								href={p.discord}
								rel="nofollow noopener"
							>
								its Discord
							</a>{/if}.
					{/if}
				</p>
			</Notice>
		{/if}

		<Players
			players={p.players}
			most={p.players_most}
			names={p.player_names}
			microsoft={p.online_mode}
			running={p.running}
		/>

		{#if p.description}
			<section class="panel">
				<h2>About</h2>
				<p class={['about', { short: long && !whole }]}>{p.description}</p>
				{#if long}
					<button class="needs-js" aria-expanded={whole} onclick={() => (whole = !whole)}>
						{whole ? 'Show less' : 'Read all of it'}
					</button>
				{/if}
			</section>
		{/if}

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
					{#if sorted.length}
						<p class="muted">
							{#if yours}The launcher installs {yours === 1 ? 'one' : yours} of them for you when you join.{:else}You
								need none of them to join.{/if}
						</p>
					{/if}
					{#if unknown}
						<Notice tone="warn">
							<p>
								{unknown === 1 ? 'One file is' : `${unknown} files are`} not known to ModKitsu, Modrinth or CurseForge.
								The launcher asks you before it downloads {unknown === 1 ? 'it' : 'them'}.
							</p>
						</Notice>
					{/if}
					{#if sorted.length}
						<Roll
							title="Mods"
							what="mods"
							items={sorted}
							name={(m) => `${m.title} ${m.file}`}
							few={6}
							wide="16rem"
							{parts}
						>
							{#snippet row(m)}
								<div class="mod">
									<ProjectIcon icon={m.picture} type="mod" />
									<div>
										<strong>{m.title || m.file}</strong>
										<span class="muted">
											{#if m.source}{siteName(m.source)}{m.version && `, ${m.version}`}{:else}Not recognised, {size(
													m.size
												)}{/if}
										</span>
									</div>
								</div>
							{/snippet}
						</Roll>
					{:else}
						<p class="muted">This server has no mods yet.</p>
					{/if}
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
							<Avatar name={owner.username} src={owner.avatar_url} />
							<a href="/users/{owner.username}">{owner.username}</a>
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
	.actions {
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
	/* About twelve lines, the last of them fading out. */
	.short {
		max-height: 18rem;
		overflow: hidden;
		mask-image: linear-gradient(#000 70%, transparent);
	}
	section > button {
		justify-self: start;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	.mod {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-width: 0;
	}
	.mod div {
		display: grid;
		min-width: 0;
	}
	/* One line for each, so that the rows are even. */
	.mod strong,
	.mod .muted {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.mod strong {
		font-weight: 500;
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
		/* Where it is and whom to ask stay in sight beside a long list. */
		aside {
			position: sticky;
			top: var(--detail-top, 5.5rem);
		}
	}
</style>
