<script lang="ts">
	import '@fontsource-variable/host-grotesk';
	import '../app.css';
	import { onMount } from 'svelte';
	import { onNavigate } from '$app/navigation';
	import { navigating, page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Logo from '#lib/components/Logo.svelte';
	import NewsMenu from '#lib/components/NewsMenu.svelte';
	import Overlays from '#lib/components/Overlays.svelte';
	import Quick, { type Entry } from '#lib/components/Quick.svelte';
	import Sky from '#lib/components/Sky.svelte';
	import Toaster from '#lib/components/Toaster.svelte';
	import Waits from '#lib/components/Waits.svelte';
	import Walker from '#lib/fox/Walker.svelte';
	import { fox } from '#lib/fox/home.svelte.ts';
	import { fetched, picture } from '#lib/fox/pictures.ts';
	import { glide, play, pressable } from '#lib/motion.ts';
	import { menu } from '#lib/popup.ts';
	import { switchTheme } from '#lib/theme.ts';
	import { travel } from '#lib/travel.ts';
	import { TYPES } from '#lib/content.ts';
	import { drift } from '#lib/drift.svelte.ts';
	import { follow, reconnect } from '#lib/live.ts';
	import { loads } from '#lib/loads.svelte.ts';
	import { SEASONS } from '#lib/season.ts';

	let { data, children } = $props();
	const browse: Entry[] = [
		{ href: '/', label: 'Home', icon: 'home' },
		{ href: '/search', label: 'Explore', icon: 'compass' },
		{ href: '/charts', label: 'Charts', icon: 'charts' },
		{ href: '/server-list', label: 'Servers', icon: 'globe' },
		{ href: '/launcher', label: 'Launcher', icon: 'download' }
	];
	const types: Entry[] = Object.entries(TYPES).map(([type, { many }]) => ({
		href: `/search?type=${type}`,
		label: many,
		icon: type as keyof typeof TYPES
	}));
	let own: Entry[] = $derived(
		data.user
			? [
					{ href: '/library', label: 'Library', icon: 'library' },
					{ href: '/friends', label: 'Friends', icon: 'people' },
					{ href: '/dashboard', label: 'Your projects', icon: 'dashboard' },
					{ href: '/organizations', label: 'Organizations', icon: 'organization' },
					{ href: '/servers', label: 'Your servers', icon: 'server' },
					{ href: '/revenue', label: 'Revenue', icon: 'revenue' }
				]
			: []
	);
	// Only shortcuts: every service checks the role itself.
	let staff: Entry[] = $derived([
		...(data.user && ['moderator', 'admin'].includes(data.user.role)
			? [{ href: '/moderation', label: 'Moderation', icon: 'moderation' } as const]
			: []),
		...(data.user?.role === 'admin'
			? ([
					{ href: '/admin/users', label: 'People', icon: 'people' },
					{ href: '/admin/fleet', label: 'Server platform', icon: 'server' },
					{ href: '/admin/tags', label: 'Lists', icon: 'tag' },
					{ href: '/admin/news', label: 'Write news', icon: 'edit' },
					{ href: '/admin/seasons', label: 'Seasons', icon: 'leaf' },
					{ href: '/admin/revenue', label: 'Share rates', icon: 'settings' },
					{ href: '/admin/payouts', label: 'Withdrawals', icon: 'revenue' }
				] as const)
			: [])
	]);
	let personal: Entry[] = $derived(
		data.user
			? [
					{ href: '/notifications', label: 'Inbox', icon: 'inbox' },
					{ href: `/users/${data.user.username}`, label: 'Your profile', icon: 'person' },
					{ href: '/settings', label: 'Settings', icon: 'settings' }
				]
			: []
	);
	const more: Entry[] = [
		{ href: '/about', label: 'About', icon: 'fox' },
		{ href: '/news', label: 'News', icon: 'flag' },
		{ href: '/changelog', label: 'Changelog', icon: 'calendar' },
		{ href: '/creators', label: 'For creators', icon: 'upload' },
		{ href: '/help', label: 'Help', icon: 'help' },
		{ href: '/docs', label: 'Documentation', icon: 'library' },
		{ href: '/developers', label: 'Developers', icon: 'code' },
		{ href: '/legal', label: 'Legal', icon: 'moderation' }
	];
	const foot: [title: string, entries: [href: string, label: string][]][] = [
		[
			'ModKitsu',
			[
				['/launcher', 'Launcher'],
				['/about', 'About'],
				['/news', 'News'],
				['/changelog', 'Changelog'],
				['/help', 'Help'],
				['/docs', 'Documentation']
			]
		],
		[
			'Create',
			[
				['/creators', 'For creators'],
				['/legal/rewards-info', 'Rewards'],
				['/developers', 'Developers'],
				['/status', 'Status']
			]
		],
		[
			'Legal',
			[
				['/legal/terms', 'Terms'],
				['/legal/content-rules', 'Content rules'],
				['/legal/copyright', 'Copyright'],
				['/legal/privacy', 'Privacy'],
				['/legal/security', 'Security']
			]
		]
	];
	let here = $derived.by(() => {
		const type = page.url.searchParams.get('type');
		// Reached from the servers, and not listed by themselves.
		if (/^\/nodes(\/|$)/.test(page.url.pathname)) return '/servers/nodes';
		if (page.url.pathname.startsWith('/play/')) return '/server-list';
		return page.url.pathname + (page.url.pathname === '/search' && type ? `?type=${type}` : '');
	});
	const current = (href: string) =>
		here === href ? 'page' : href !== '/' && here.startsWith(`${href}/`) ? 'true' : undefined;
	let returnTo = $derived(encodeURIComponent(page.url.pathname + page.url.search));

	const slide = glide();
	const slideDock = glide();
	let nav: HTMLElement;
	let main: HTMLElement;
	let you = $state<HTMLElement>();
	let news = $state<HTMLElement>();
	onNavigate(() => {
		for (const open of [you, news, nav]) if (open?.matches(':popover-open')) open.hidePopover();
	});
	// app.css decides from the screen and the choice; what came out of it is asked back.
	let named = $state(true);
	const look = () => (named = getComputedStyle(nav).getPropertyValue('--named') === '1');
	onMount(look);
	// The policy of the site ignores style attributes that come with the page, such as the length of a bar.
	// Set from here they count, and Svelte only sets those that change.
	onMount(() => {
		for (const e of document.querySelectorAll<HTMLElement>('[style]'))
			e.style.cssText = e.getAttribute('style')!;
	});
	function resize() {
		const width = named ? 'small' : 'wide';
		document.documentElement.dataset.nav = width;
		document.cookie = `nav=${width}; path=/; max-age=31536000; samesite=lax`;
		look();
	}
	// What the page shows that others may change meanwhile.
	let watched = $derived.by(() => {
		const project = page.data.project as { id: string } | undefined | null;
		const at = page.url.pathname;
		return [
			project && `project.${project.id}`,
			page.data.topic as string | undefined,
			staff.length && at.startsWith('/moderation') && 'moderation',
			data.user?.role === 'admin' && at.startsWith('/admin/fleet') && 'fleet'
		]
			.filter(Boolean)
			.join(' ');
	});
	let who = $derived(data.user?.username ?? '');
	$effect(() => {
		if (who || watched) return follow('season', ...watched.split(' ').filter(Boolean));
	});
	let before: string | undefined;
	$effect(() => {
		if (before !== undefined && before !== who) reconnect();
		before = who;
	});
	travel(() => main);
	$effect(() => pressable(document.body));
	// The picture for waiting has to be there before somebody waits.
	$effect(() => {
		const src = picture('run', data.season);
		const timer = setTimeout(() => fetched(src), 5000);
		return () => clearTimeout(timer);
	});
</script>

{#snippet links(entries: Entry[])}
	<ul>
		{#each entries as { href, label, icon } (href)}
			<li>
				<a {href} aria-current={current(href)} data-tip={label}>
					{#if current(href)}<span class="marker" {@attach slide}></span>{/if}
					<Icon name={icon} />
					<span class="label">{label}</span>
					{#if href === '/friends' && data.friendsOnline}
						<span class="here">{data.friendsOnline}<span class="visually-hidden"> online</span></span>
					{/if}
				</a>
			</li>
		{/each}
	</ul>
{/snippet}

<svelte:window onresize={look} />
<a class="skip button" href="#main">Skip to content</a>
<Sky season={data.season} />

<header class="top">
	<div class="bar">
		<a class="brand" href="/" aria-label="ModKitsu, home"><Logo /><span>ModKitsu</span></a>
		<Quick pages={[...browse, ...types, ...own, ...personal, ...staff, ...more]} />
		<div class="end">
			<button
				type="button"
				class="needs-js quiet theme"
				aria-label="Switch between light and dark"
				data-tip="Light or dark"
				onclick={() => void switchTheme()}
			>
				<Icon name="sun" /><Icon name="moon" />
			</button>
			{#if data.user}
				<button type="button" class="quiet inbox" popovertarget="news" data-tip="Inbox">
					<Icon name="inbox" /><span class="visually-hidden">Inbox</span>
					{#if data.unread}<span class="count">
							{data.unread > 99 ? '99+' : data.unread}<span class="visually-hidden"> unread</span>
						</span>{/if}
				</button>
				<NewsMenu bind:element={news} items={data.latest ?? []} unread={data.unread ?? 0} />
				<button type="button" class="quiet account" popovertarget="you" data-tip="Your account">
					<Avatar name={data.user.display_name || data.user.username} src={data.user.avatar_url} />
					<span class="visually-hidden">Your account</span>
				</button>
				<div id="you" popover="auto" class="pop menu" bind:this={you} ontoggle={menu}>
					<p>
						<strong>{data.user.display_name || data.user.username}</strong>
						<small>{data.user.username}</small>
					</p>
					<a class="button" href="/users/{data.user.username}"><Icon name="person" />Your profile</a>
					<a class="button" href="/settings"><Icon name="settings" />Settings</a>
					<form method="POST" action="/signin?/signout">
						<button><Icon name="leave" />Sign out</button>
					</form>
				</div>
			{:else if data.owesCode}
				<a class="button primary code" href="/signin/2fa?next={returnTo}">Enter your code</a>
			{:else if !page.url.pathname.startsWith('/signin')}
				<a class="button primary" href="/signin?next={returnTo}">Sign in</a>
			{/if}
		</div>
	</div>
</header>

<!-- A column beside the page; on phones a sheet that opens from the dock, also without JavaScript. -->
<nav
	id="nav"
	popover="auto"
	aria-label="Main"
	bind:this={nav}
	onbeforetoggle={(e) => {
		if (e.newState === 'open') play(nav, { transform: ['translateY(100%)', 'translateY(0%)'] }, 'soft');
	}}
>
	<a class="brand" href="/" aria-label="ModKitsu, home"><Logo /><span class="label">ModKitsu</span></a>
	<div class="entries">
		{@render links(browse)}
		{@render links(types)}
		{#if own.length}{@render links(own)}{/if}
		{#if staff.length}{@render links(staff)}{/if}
	</div>
	<div class="foot">
		{#if data.season !== 'none'}
			{let { drift: name, icon } = $derived(SEASONS[data.season])}
			<button
				type="button"
				class="needs-js quiet foxes"
				aria-pressed={drift.on}
				data-tip={name}
				onclick={() => drift.toggle()}
			>
				<Icon name={icon} /><span class="label">{name}</span>
			</button>
		{/if}
		<button
			type="button"
			class="needs-js quiet foxes"
			aria-pressed={fox.out}
			data-tip="Mascot"
			onclick={() => fox.toggle()}
		>
			<Icon name="fox" /><span class="label">Mascot</span>
		</button>
		<button
			type="button"
			class="needs-js quiet fold"
			data-tip={named ? 'Collapse sidebar' : 'Expand sidebar'}
			onclick={resize}
		>
			<Icon name="sidebar" />
			<!-- Seen only while the sidebar is wide, so it need not change while it fades. -->
			<span class="label" aria-hidden="true">Collapse sidebar</span>
			<span class="visually-hidden">{named ? 'Collapse sidebar' : 'Expand sidebar'}</span>
		</button>
	</div>
</nav>

<div class="shell">
	<main id="main" tabindex="-1" bind:this={main}>{@render children()}</main>
	<footer>
		<div class="panel colophon">
			<div class="about">
				<a class="home-link" href="/"><Logo />ModKitsu</a>
				<p>Mods and servers for Minecraft: Java Edition. Free and open source.</p>
				<div class="row">
					<a class="button" href="https://discord.gg/uwvSB4zKtS">Discord</a>
					<a class="button" href="https://github.com/SkyTeamExec/modkitsu">GitHub</a>
				</div>
			</div>
			<div class="columns">
				{#each foot as [title, entries] (title)}
					<div>
						<h2>{title}</h2>
						<ul>
							{#each entries as [href, label] (href)}
								<li><a {href}>{label}</a></li>
							{/each}
						</ul>
					</div>
				{/each}
			</div>
			<div class="fine">
				<p>© {new Date().getFullYear()} ModKitsu contributors. Free software under the GNU AGPL 3.0.</p>
				<p>
					ModKitsu is not an official Minecraft product. It is not approved by or associated with Mojang or
					Microsoft.
				</p>
			</div>
		</div>
	</footer>
</div>

<div class="dock" role="navigation" aria-label="Shortcuts">
	{#each [...browse.slice(0, 3), ...personal.slice(0, 1)] as { href, label, icon } (href)}
		<a {href} aria-current={current(href)}>
			{#if current(href)}<span class="marker" {@attach slideDock}></span>{/if}
			<Icon name={icon} />{label}
			{#if label === 'Inbox' && data.unread}<span class="dot">
					<span class="visually-hidden">{data.unread} unread</span>
				</span>{/if}
		</a>
	{/each}
	<button type="button" class="quiet" popovertarget="nav"><Icon name="menu" />Menu</button>
</div>

<Walker />
{#if navigating.to || loads.now}<Waits />{/if}
<Toaster />
<Overlays />

<style>
	ul {
		padding: 0;
		list-style: none;
	}
	#nav {
		view-transition-name: nav;
		flex-direction: column;
		gap: 0.75rem;
		inset: auto 0 0;
		width: 100%;
		max-width: none;
		max-height: 88dvh;
		margin: 0;
		padding: 1rem 0.75rem calc(1rem + env(safe-area-inset-bottom));
		overflow-y: auto;
		border: 1px solid var(--line);
		border-width: 1px 0 0;
		border-radius: 1.5rem 1.5rem 0 0;
		background: var(--panel);
		color: inherit;
	}
	#nav:popover-open {
		display: flex;
		overscroll-behavior: contain;
	}
	#nav::backdrop {
		background: rgb(var(--veil) / 0.55);
	}
	/* A panel that floats like the sidebar. Above it nothing of the page shows through. */
	.top {
		view-transition-name: top;
		position: sticky;
		z-index: 3;
		top: 0;
		padding: 0.5rem 0.5rem 0;
		background: linear-gradient(var(--ground) 1.5rem, transparent 1.5rem);
	}
	.bar {
		display: flex;
		align-items: center;
		gap: 0.25rem;
		height: 3.5rem;
		padding-inline: 0.25rem 0.35rem;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
	}
	.end {
		display: flex;
		flex: none;
		align-items: center;
		gap: 0.25rem;
	}
	.end > .button.primary {
		margin-inline-start: 0.25rem;
		border-radius: 0.75rem;
	}
	.end > .quiet {
		width: 2.75rem;
		padding: 0;
		border-radius: 0.75rem;
		font-size: 1.25rem;
	}
	.inbox,
	#nav .brand {
		display: none;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		min-height: 2.75rem;
		padding-inline: 0.5rem;
		border-radius: 0.7rem;
		color: inherit;
		font-size: 1.25rem;
		font-weight: 600;
		letter-spacing: -0.03em;
		text-decoration: none;
	}
	.entries {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-content: start;
		gap: 0.75rem;
	}
	.entries ul + ul {
		padding-top: 0.75rem;
		border-top: 1px solid var(--line);
	}
	nav li a:not(.button) {
		position: relative;
		isolation: isolate;
		display: flex;
		align-items: center;
		gap: 0.8rem;
		min-height: 2.5rem;
		padding: 0 0.85rem;
		border-radius: 0.7rem;
		color: var(--ink-2);
		text-decoration: none;
		white-space: nowrap;
	}
	nav li a:not(.button) > :global(svg) {
		width: 1.2rem;
		height: 1.2rem;
	}
	nav li a:not(.button):hover {
		background: var(--hover);
		color: var(--ink);
	}
	nav li a[aria-current] {
		color: var(--ink);
		font-weight: 500;
	}
	.here {
		margin-inline-start: auto;
		padding: 0 0.4rem;
		border: 1px solid var(--ok);
		border-radius: 0.4rem;
		font-size: 0.75rem;
		font-weight: 600;
		opacity: var(--named, 1);
	}
	.marker {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 0.7rem;
		background: var(--marker);
		transform-origin: 0 0;
	}
	.inbox {
		position: relative;
	}
	.count {
		position: absolute;
		top: 0;
		left: 55%;
		padding: 0 0.35rem;
		border-radius: 0.4rem;
		background: var(--accent);
		color: var(--on-accent);
		font-size: 0.75rem;
		font-weight: 600;
	}
	/* Whichever light is up. */
	.theme > :global(svg:last-child) {
		display: none;
	}
	:global(:root[data-theme='dark']) .theme > :global(svg:first-child) {
		display: none;
	}
	:global(:root[data-theme='dark']) .theme > :global(svg:last-child) {
		display: block;
	}
	@media (prefers-color-scheme: dark) {
		:global(:root[data-theme='']) .theme > :global(svg:first-child) {
			display: none;
		}
		:global(:root[data-theme='']) .theme > :global(svg:last-child) {
			display: block;
		}
	}
	.foot {
		display: grid;
		flex: none;
		margin-top: auto;
	}
	.foot button {
		justify-content: start;
		gap: 0.8rem;
		min-width: 0;
		min-height: 2.5rem;
		padding: 0 0.8rem;
		border-radius: 0.7rem;
		color: var(--ink-2);
		font-weight: 400;
	}
	.foot button > :global(svg) {
		width: 1.2rem;
		height: 1.2rem;
	}
	.foxes[aria-pressed='true'] {
		color: var(--link);
	}
	.account:has(+ :popover-open) {
		background: var(--hover);
	}
	#you p {
		display: grid;
		max-width: 16rem;
		padding: 0.6rem 0.8rem;
		line-height: 1.3;
		overflow-wrap: anywhere;
	}
	#you strong {
		font-weight: 500;
	}
	#you small {
		color: var(--ink-2);
	}

	.shell {
		--column: 76rem;
		--gutter: 1rem;
		container-type: inline-size;
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		grid-template-rows: 1fr auto;
		min-height: calc(100dvh - 4rem);
		padding-bottom: 5rem;
	}
	main {
		view-transition-name: page;
		width: 100%;
		min-width: 0;
		max-width: calc(var(--column) + 2 * var(--gutter));
		margin-inline: auto;
		padding: 1.5rem var(--gutter) 2.5rem;
	}
	main:has(> :global(.home)) {
		padding-top: 0.5rem;
	}
	main:focus {
		outline: none;
	}
	footer {
		width: 100%;
		max-width: calc(var(--column) + 2 * var(--gutter));
		margin-inline: auto;
		padding: 1.5rem var(--gutter) 2.5rem;
	}
	/* On a card of its own: the hills and what falls over them do not run through the words. */
	.colophon {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 2rem 3rem;
		padding: clamp(1.25rem, 3vw, 2rem);
	}
	.about {
		display: grid;
		align-content: start;
		gap: 0.75rem;
		max-width: 20rem;
	}
	.home-link {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		color: var(--ink);
		font-size: 1.25rem;
		font-weight: 600;
		text-decoration: none;
	}
	.columns {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr));
		align-content: start;
		gap: 1.5rem 1rem;
	}
	footer h2 {
		margin-bottom: 0.25rem;
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 500;
		letter-spacing: 0;
	}
	footer ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	footer ul a {
		display: inline-flex;
		align-items: center;
		min-height: 2rem;
		padding: 0;
		color: var(--ink);
		font-size: var(--small);
		text-decoration: none;
	}
	footer ul a:hover {
		text-decoration: underline;
	}
	footer p {
		font-size: var(--small);
	}
	.fine {
		display: grid;
		grid-column: 1 / -1;
		gap: 0.25rem;
		padding-top: 1.25rem;
		border-top: 1px solid var(--line);
		color: var(--ink-2);
	}
	@media (min-width: 56rem) {
		.colophon {
			grid-template-columns: minmax(0, 1fr) minmax(0, 2fr);
		}
	}

	.dock {
		view-transition-name: dock;
		position: fixed;
		z-index: 2;
		inset: auto 0.5rem calc(0.5rem + env(safe-area-inset-bottom));
		display: grid;
		grid-auto-columns: 1fr;
		grid-auto-flow: column;
		padding: 0.3rem;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
		box-shadow: var(--shadow);
	}
	.dock > * {
		position: relative;
		isolation: isolate;
		display: grid;
		justify-items: center;
		align-content: center;
		gap: 0.1rem;
		min-width: 0;
		min-height: 3.1rem;
		padding: 0;
		border-radius: 0.8rem;
		color: var(--ink-2);
		font-size: 0.75rem;
		font-weight: 500;
		text-decoration: none;
	}
	.dock > * > :global(svg) {
		width: 1.35rem;
		height: 1.35rem;
	}
	.dock [aria-current] {
		color: var(--ink);
	}
	.dot {
		position: absolute;
		top: 0.35rem;
		left: calc(50% + 0.5rem);
		width: 0.6rem;
		height: 0.6rem;
		border-radius: 0.15rem;
		background: var(--accent);
	}

	/* The fox alone stands for the name where both do not fit. */
	@media (max-width: 22.49rem) {
		.brand span {
			display: none;
		}
	}
	@media (max-width: 26rem) {
		.top:has(.code) .brand span {
			display: none;
		}
	}
	/* Below this the sidebar has one width. */
	@media (max-width: 63.99rem) {
		.fold {
			display: none;
		}
	}
	@media (min-width: 48rem) {
		.dock {
			display: none;
		}
		.inbox {
			display: inline-flex;
		}
		.bar .brand {
			display: none;
		}
		#nav .brand {
			display: flex;
			flex: none;
		}
		.top {
			margin-inline-start: calc(var(--nav) + 0.75rem);
			padding: 0.75rem 0.75rem 0;
			transition: margin-inline-start 0.4s cubic-bezier(0.3, 0.8, 0.2, 1);
		}
		/* Opening and folding moves this edge only: the icons stay where they are. */
		#nav {
			display: flex;
			z-index: 2;
			inset: 0.75rem auto 0.75rem 0.75rem;
			width: var(--nav);
			height: auto;
			max-height: none;
			padding: 0.75rem;
			overflow: hidden;
			border-width: 1px;
			border-radius: 1.25rem;
			transition: width 0.4s cubic-bezier(0.3, 0.8, 0.2, 1);
		}
		/* The entries scroll on a low screen; what stands above and below them stays. */
		.entries {
			flex: 0 1 auto;
			margin: -0.3rem;
			padding: 0.3rem;
			overflow: hidden auto;
			scrollbar-width: none;
		}
		.label {
			opacity: var(--named);
			transition: opacity 0.2s;
		}
		.shell {
			--gutter: 1.5rem;
			margin-inline-start: calc(var(--nav) + 0.75rem);
			padding-bottom: 3rem;
			transition: margin-inline-start 0.4s cubic-bezier(0.3, 0.8, 0.2, 1);
		}
		main {
			padding-bottom: 5rem;
		}
	}
	@media (min-width: 80rem) {
		.shell {
			--gutter: 2rem;
		}
	}
</style>
