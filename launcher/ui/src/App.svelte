<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import Icon, { type IconName } from '#web/lib/components/Icon.svelte';
	import Quick from '#web/lib/components/Quick.svelte';
	import Sky from '#web/lib/components/Sky.svelte';
	import Toaster from '#web/lib/components/Toaster.svelte';
	import Agree from '#web/lib/components/overlays/Confirm.svelte';
	import Tooltip from '#web/lib/components/overlays/Tooltip.svelte';
	import Validity from '#web/lib/components/overlays/Validity.svelte';
	import { glide, pressable } from '#web/lib/motion.ts';
	import { veil } from '#web/lib/popup.ts';
	import Waits from '#web/lib/components/Waits.svelte';
	import Walker from '#web/lib/fox/Walker.svelte';
	import { follow, reconnect } from '#web/lib/live.ts';
	import { loads } from '#web/lib/loads.svelte.ts';
	import Account from './Account.svelte';
	import { arrive } from './arrive.ts';
	import Bar from './Bar.svelte';
	import Confirm from './Confirm.svelte';
	import Discover from './Discover.svelte';
	import Friends from './Friends.svelte';
	import JoinWorld from './JoinWorld.svelte';
	import { find } from './find.ts';
	import Home from './Home.svelte';
	import InstancePage from './InstancePage.svelte';
	import Jobs from './Jobs.svelte';
	import Joining from './Joining.svelte';
	import Project from './Project.svelte';
	import Settings from './Settings.svelte';
	import Site from './Site.svelte';
	import Skins from './Skins.svelte';
	import { save } from './kit/bridge.ts';
	import { open, page, placeOf, reloadRoot, shown, waiting } from './kit/pages.svelte.ts';
	import { app, go, renew, start, view, type View } from './state.svelte.ts';
	import { invited, linked } from './words.ts';

	/** Those with a path are pages of the site. */
	const pages = [
		['home', 'Home', 'home'],
		['discover', 'Discover', 'compass'],
		['friends', 'Friends', 'people'],
		['skins', 'Skins', 'person'],
		['/library', 'Library', 'library'],
		['/notifications', 'Inbox', 'inbox'],
		['/server-list', 'Servers', 'globe'],
		['/servers', 'Your servers', 'server'],
		['/dashboard', 'Your projects', 'dashboard'],
		['/organizations', 'Organizations', 'organization'],
		['settings', 'Settings', 'settings']
	] as const satisfies [string, string, IconName][];
	// The same, by the addresses that lead there.
	const quick = pages.map(([to, label, icon]) => ({
		href:
			{ home: '/', discover: '/search', skins: '/settings/skins', settings: '#settings' }[to as string] ?? to,
		label,
		icon
	}));
	// Only the icons are seen then, as in the styles below.
	const narrow = new MediaQuery('(max-width: 52rem)');
	let main: HTMLElement;
	const marker = glide();
	let now = $derived(view());
	let first = $derived.by(() => {
		const view = app.views[0]!;
		if (view.page !== 'site') return view.page;
		return (
			pages.find(([to]) => view.url === to || view.url.startsWith(`${to}/`))?.[0] ??
			// Its machines are a part of it, and the page of a server of the list.
			(view.url.startsWith('/nodes')
				? '/servers'
				: view.url.startsWith('/play/')
					? '/server-list'
					: undefined)
		);
	});

	let crashed = $state(false);
	$effect(() => {
		if (app.crash) crashed = true;
	});
	// The season, the number beside the inbox and whether a code is owed. Without a connection all stays.
	let who = $derived(app.me === undefined ? undefined : (app.me?.id ?? ''));
	$effect(() => {
		if (who === undefined) return;
		const look = () => document.hidden || reloadRoot().catch((cause) => console.warn(cause));
		look();
		const timer = setInterval(look, 5 * 60_000);
		// Also when somebody comes back, perhaps from changing something on the site.
		window.addEventListener('focus', look);
		return () => {
			clearInterval(timer);
			window.removeEventListener('focus', look);
		};
	});
	// What they change elsewhere, such as in the browser, is seen here at once.
	let project = $derived((page.data.project as { id: string } | undefined)?.id);
	let topic = $derived(page.data.topic as string | undefined);
	$effect(() =>
		follow('launcher', 'season', ...(project ? [`project.${project}`] : []), ...(topic ? [topic] : []))
	);
	let before: string | undefined;
	$effect(() => {
		if (before !== undefined && before !== who) reconnect();
		before = who;
	});

	/** No link may replace the launcher: it leads to a page of ours, or out through the browser. */
	function leave(e: MouseEvent) {
		const link = (e.target as Element).closest('a');
		if (!link || e.defaultPrevented) return;
		e.preventDefault();
		if (save(link)) return;
		const to = link.getAttribute('href') ?? '';
		const project = linked(to);
		const server = invited(to);
		if (project) go({ page: 'project', source: 'modkitsu', id: project });
		else if (server) void open(server);
		else if (to === '#settings') go({ page: 'settings' });
		else if (to.startsWith('#')) document.getElementById(to.slice(1))?.scrollIntoView();
		else {
			const reset = !link.closest('[data-sveltekit-reset="false"]');
			void open(to, { replace: !reset || 'back' in link.dataset, reset });
		}
	}

	function guard(e: DragEvent) {
		if (e.defaultPrevented || !e.dataTransfer?.types.includes('Files')) return;
		if (e.target instanceof HTMLInputElement && e.target.type === 'file') return;
		e.preventDefault();
		e.dataTransfer.dropEffect = 'none';
	}

	/** How far each was read, for whoever comes back to it. */
	const tops = new WeakMap<View, number>();
	$effect(() => main.scrollTo(0, tops.get(now) ?? 0));
	// Also from one page of the site to another, which is the same view here. Not from one tab to the next.
	let where = $derived(
		now.page === 'site' ? placeOf(new URL(shown()?.url ?? '/', location.origin).pathname) : now
	);
	$effect(() => {
		if (where) return arrive(main);
	});
	$effect(() => {
		start().catch((cause) => (app.problem = String(cause)));
		document.addEventListener('beforetoggle', veil, true);
		return pressable(document.body);
	});
</script>

<!-- Who misses a place for files must not lose the launcher to a page that shows the file. -->
<svelte:window ondragover={guard} ondrop={guard} />
<Sky season={page.data.season} />
<Toaster />
<Tooltip />
<Validity />
<Agree />
{#if waiting() || loads.now}<Waits />{/if}
<Walker />
{#if app.joinCode}
	{#key app.joinCode}
		<JoinWorld bind:open={() => !!app.joinCode, (open) => open || (app.joinCode = '')} given={app.joinCode} />
	{/key}
{/if}
<Bar>
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="quick" onclick={leave}><Quick pages={quick} {find} /></div>
</Bar>
<div class="window">
	<nav id="nav" aria-label="Main">
		<ul>
			{#each pages as [to, name, icon] (to)}
				<li>
					<button
						type="button"
						title={narrow.current ? name : undefined}
						aria-current={first === to ? 'page' : undefined}
						onclick={() => (to.startsWith('/') ? open(to, { fresh: true }) : go({ page: to } as View))}
					>
						{#if first === to}<i {@attach marker}></i>{/if}
						<Icon name={icon} /><span>{name}</span>
						{#if to === '/notifications' && app.unread}
							<b>{app.unread > 99 ? '99+' : app.unread}<span class="visually-hidden"> unread</span></b>
						{/if}
					</button>
				</li>
			{/each}
		</ul>
		{#if app.newer}
			{const { version } = $derived(app.newer)}
			<button
				type="button"
				class="newer"
				title={narrow.current ? `Update to ${version}` : undefined}
				disabled={app.busy.renew}
				onclick={renew}
			>
				<Icon name="download" /><span>Update to {version}</span>
			</button>
		{/if}
		<Account narrow={narrow.current} />
	</nav>
	<div class="side">
		<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
		<main
			bind:this={main}
			tabindex="-1"
			onscroll={() => tops.set(now, main.scrollTop)}
			onclick={leave}
			onauxclick={leave}
		>
			{#if now.page === 'home'}<Home />
			{:else if now.page === 'friends'}<Friends />
			{:else if now.page === 'skins'}<Skins />
			{:else if now.page === 'site'}<Site view={now} />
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

<Joining />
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
	:global(:root) {
		--bar: 2.25rem;
	}
	.quick {
		width: 100%;
	}
	.window {
		display: grid;
		grid-template-columns: 14rem minmax(0, 1fr);
		height: calc(100dvh - var(--bar));
	}
	nav {
		display: grid;
		grid-template-rows: 1fr;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.75rem;
		min-height: 0;
		margin: 0 0 0.75rem 0.75rem;
		padding: 0.75rem;
		overflow: hidden auto;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
	}
	ul {
		display: grid;
		align-content: start;
		gap: 0.15rem;
		padding: 0;
		list-style: none;
	}
	li button,
	.newer {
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
	:is(li button, .newer):hover {
		background: var(--hover);
		color: var(--ink);
	}
	li button {
		position: relative;
		isolation: isolate;
	}
	/* It comes over from the entry that had it. */
	li i {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: inherit;
		background: var(--marker);
		transform-origin: 0 0;
	}
	button[aria-current] {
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
	li b {
		margin-inline-start: auto;
		padding: 0 0.45rem;
		border-radius: 99rem;
		background: var(--accent);
		color: var(--on-accent);
		font-size: 0.8rem;
		font-weight: 600;
		line-height: 1.25rem;
	}
	.side {
		display: grid;
		grid-template-rows: minmax(0, 1fr) auto;
		min-height: 0;
	}
	/* Cards answer the cursor. What arrives later is simply there. */
	@media (prefers-reduced-motion: no-preference) {
		main :global(:is(ul, ol) > li) {
			transition: translate 0.35s var(--spring);
		}
		main :global(:is(ul, ol) > li:hover) {
			translate: 0 -2px;
		}
	}
	main {
		/* What is only read aloud is placed in here, or the window would scroll as well. */
		position: relative;
		overflow-y: auto;
		padding: 0.5rem 1.5rem 1.75rem;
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
		li button,
		.newer {
			justify-content: center;
		}
		li b {
			position: absolute;
			top: 0;
			right: 0;
		}
		/* Still read aloud. */
		li button > span,
		.newer span {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
	}
</style>
