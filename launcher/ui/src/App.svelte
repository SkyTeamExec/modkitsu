<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import Avatar from '#web/lib/components/Avatar.svelte';
	import Icon, { type IconName } from '#web/lib/components/Icon.svelte';
	import Logo from '#web/lib/components/Logo.svelte';
	import Sky from '#web/lib/components/Sky.svelte';
	import Toaster from '#web/lib/components/Toaster.svelte';
	import { pressable } from '#web/lib/motion.ts';
	import { veil } from '#web/lib/popup.ts';
	import Confirm from './Confirm.svelte';
	import Discover from './Discover.svelte';
	import Hub from './Hub.svelte';
	import Home from './Home.svelte';
	import InstancePage from './InstancePage.svelte';
	import Jobs from './Jobs.svelte';
	import Project from './Project.svelte';
	import Settings from './Settings.svelte';
	import Skins from './Skins.svelte';
	import { api } from './api.ts';
	import { act, app, go, start, view, type View } from './state.svelte.ts';

	const pages = [
		['home', 'Home', 'home'],
		['discover', 'Discover', 'search'],
		['skins', 'Skins', 'person'],
		['site', 'ModKitsu', 'globe'],
		['settings', 'Settings', 'settings']
	] as const satisfies [string, string, IconName][];
	// Only the icons are seen then, as in the styles below.
	const narrow = new MediaQuery('(max-width: 52rem)');
	let main: HTMLElement;
	let now = $derived(view());
	let first = $derived(app.views[0]!.page);
	let player = $derived(app.players?.all.find((a) => a.uuid === app.players?.active));

	let crashed = $state(false);
	$effect(() => {
		if (app.crash) crashed = true;
	});
	/** How far each was read, for whoever comes back to it. */
	const tops = new WeakMap<View, number>();
	$effect(() => main.scrollTo(0, tops.get(now) ?? 0));
	$effect(() => {
		start().catch((cause) => (app.problem = String(cause)));
		document.addEventListener('beforetoggle', veil, true);
		return pressable(document.body);
	});
</script>

<Sky season="none" />
<Toaster />
<div class="window">
	<nav aria-label="Main">
		<div class="brand"><Logo /><span>ModKitsu</span></div>
		<ul>
			{#each pages as [page, name, icon] (page)}
				<li>
					<button
						type="button"
						title={narrow.current ? name : undefined}
						aria-current={first === page ? 'page' : undefined}
						onclick={() => go({ page })}
					>
						<Icon name={icon} /><span>{name}</span>
					</button>
				</li>
			{/each}
		</ul>
		{#if app.newer}
			{const { version, installs } = $derived(app.newer)}
			<button
				type="button"
				class="newer"
				title={narrow.current ? `Update to ${version}` : undefined}
				disabled={app.busy.renew}
				onclick={() =>
					act('renew', () =>
						installs ? api.renew() : api.openPage({ url: 'https://modkitsu.my.id/launcher' })
					)}
			>
				<Icon name="download" /><span>Update to {version}</span>
			</button>
		{/if}
		<button
			type="button"
			class="player"
			title={narrow.current ? 'ModKitsu account' : undefined}
			onclick={() => go({ page: 'site' })}
		>
			<Avatar name={app.me?.username ?? '?'} src={app.me?.avatar_url} />
			<span>
				<b>{app.me?.username ?? 'Not signed in'}</b>
				<small>{player ? `Plays as ${player.name}` : 'ModKitsu account'}</small>
			</span>
		</button>
	</nav>
	<div class="side">
		<main bind:this={main} tabindex="-1" onscroll={() => tops.set(now, main.scrollTop)}>
			{#if now.page === 'home'}<Home />
			{:else if now.page === 'skins'}<Skins />
			{:else if now.page === 'site'}<Hub />
			{:else if now.page === 'settings'}<Settings />
			{:else if now.page === 'discover'}{#key now}<Discover view={now} />{/key}
			{:else if now.page === 'project'}{#key now}<Project
						source={now.source}
						id={now.id}
						sources={now.sources}
						into={now.into}
					/>{/key}
			{:else if now.page === 'instance'}{#key now.id}<InstancePage id={now.id} />{/key}{/if}
		</main>
		<Jobs />
	</div>
</div>

<Confirm
	bind:open={crashed}
	title="{app.crash?.name ?? 'The game'} has crashed"
	yes="Open the instance"
	onyes={() => app.crash && go({ page: 'instance', id: app.crash.instance })}
>
	<p>
		{app.crash?.words ??
			'The launcher does not know why. Its logs say more; you find them on the page of the instance.'}
	</p>
</Confirm>

<style>
	.window {
		display: grid;
		grid-template-columns: 14rem minmax(0, 1fr);
		height: 100dvh;
	}
	nav {
		display: grid;
		grid-template: auto 1fr / minmax(0, 1fr);
		gap: 0.75rem;
		min-height: 0;
		margin: 0.75rem 0 0.75rem 0.75rem;
		padding: 0.75rem;
		overflow: hidden auto;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		min-height: 2.75rem;
		padding-inline: 0.7rem;
		font-size: 1.25rem;
		font-weight: 600;
		letter-spacing: -0.03em;
	}
	ul {
		display: grid;
		align-content: start;
		gap: 0.15rem;
		padding: 0;
		list-style: none;
	}
	button {
		justify-content: start;
		gap: 0.8rem;
		width: 100%;
		min-height: 2.5rem;
		padding: 0 0.85rem;
		border: 0;
		border-radius: 0.7rem;
		background: none;
		color: var(--ink-2);
		font-weight: 400;
	}
	button:hover {
		background: var(--hover);
		color: var(--ink);
	}
	button[aria-current] {
		background: var(--marker);
		color: var(--ink);
		font-weight: 500;
	}
	li > button > :global(svg) {
		width: 1.2rem;
		height: 1.2rem;
	}
	.newer {
		margin-bottom: 0.35rem;
		border: 1px solid var(--accent);
		color: var(--ink);
	}
	.player {
		min-height: 3.25rem;
		padding-inline: 0.5rem;
		text-align: start;
	}
	.player > span:last-child {
		display: grid;
		min-width: 0;
		overflow: hidden;
		color: var(--ink);
		line-height: 1.3;
	}
	b,
	small {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	b {
		font-weight: 500;
	}
	small {
		color: var(--ink-2);
		font-size: 0.8rem;
		font-weight: 400;
	}
	.side {
		display: grid;
		grid-template-rows: minmax(0, 1fr) auto;
		min-height: 0;
	}
	main {
		overflow-y: auto;
		padding: 1.75rem 1.5rem;
		outline: 0;
		container-type: inline-size;
	}
	@media (max-width: 52rem) {
		.window {
			grid-template-columns: 5rem minmax(0, 1fr);
		}
		nav {
			padding-inline: 0.5rem;
		}
		.brand {
			justify-content: center;
			padding: 0;
		}
		button {
			justify-content: center;
		}
		/* Still read aloud. */
		.brand > span,
		li span,
		.newer span,
		.player > span:last-child {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
	}
</style>
