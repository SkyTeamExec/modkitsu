<script lang="ts">
	import '@fontsource-variable/host-grotesk';
	import '../app.css';
	import { afterNavigate, onNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import Icon, { type IconName } from '#lib/components/Icon.svelte';
	import Logo from '#lib/components/Logo.svelte';
	import Toaster from '#lib/components/Toaster.svelte';
	import { glide, play, pressable } from '#lib/motion.ts';
	import { TYPES } from '#lib/content.ts';

	let { data, children } = $props();
	type Entry = { href: string; label: string; icon: IconName };
	const explore: Entry[] = [{ href: '/search', label: 'Explore', icon: 'search' }];
	const types: Entry[] = Object.entries(TYPES).map(([type, { many }]) => ({
		href: `/search?type=${type}`,
		label: many,
		icon: type as IconName
	}));
	let own: Entry[] = $derived([
		{ href: '/dashboard', label: 'Your projects', icon: 'dashboard' },
		{ href: '/revenue', label: 'Revenue', icon: 'revenue' },
		{ href: '/settings', label: 'Settings', icon: 'settings' },
		// Only a shortcut: every service checks the role itself.
		...(data.user && ['moderator', 'admin'].includes(data.user.role)
			? [{ href: '/moderation', label: 'Moderation', icon: 'moderation' } as const]
			: []),
		...(data.user?.role === 'admin'
			? [{ href: '/admin/revenue', label: 'Share rates', icon: 'revenue' } as const]
			: [])
	]);
	let here = $derived.by(() => {
		const type = page.url.searchParams.get('type');
		return page.url.pathname + (page.url.pathname === '/search' && type ? `?type=${type}` : '');
	});
	// Pages of an account get a side menu; the public ones have the whole width.
	let working = $derived(
		!!data.user &&
			/^\/(dashboard|revenue|settings|moderation|admin|notifications)(\/|$)/.test(page.url.pathname)
	);
	// These two have a search box of their own.
	let headerSearch = $derived(page.url.pathname !== '/' && page.url.pathname !== '/search');
	let returnTo = $derived(encodeURIComponent(page.url.pathname + page.url.search));

	let over = $state('');
	const slide = glide();
	let nav: HTMLElement;
	let main: HTMLElement;
	onNavigate(() => {
		if (nav.matches(':popover-open')) nav.hidePopover();
	});
	// Another page rises into place; a filter or a tab of the same one does not.
	afterNavigate(({ from, to, type }) => {
		const part = (url?: URL) => url?.pathname.split('/').slice(1, 3).join('/');
		if (type !== 'enter' && part(from?.url) !== part(to?.url))
			play(main, { transform: ['translateY(12px)', 'translateY(0px)'] });
	});
	$effect(() => pressable(document.body));
</script>

{#snippet links(entries: Entry[])}
	<ul>
		{#each entries as { href, label, icon } (href)}
			<li>
				<a
					{href}
					aria-current={here === href ? 'page' : here.startsWith(`${href}/`) ? 'true' : undefined}
					onpointerenter={() => (over = href)}
				>
					{#if over === href}<span class="glide" {@attach slide}></span>{/if}
					<Icon name={icon} />{label}
				</a>
			</li>
		{/each}
	</ul>
{/snippet}
{#snippet brand()}
	<a class="brand" href="/"><Logo />ModKitsu</a>
{/snippet}

<a class="skip button" href="#main">Skip to content</a>
<div class="shell">
	<header>
		<div class="bar">
			<button type="button" class="quiet menu" popovertarget="nav" aria-label="Menu">
				<Icon name="menu" />
			</button>
			{@render brand()}
			<!-- A popover on narrow screens, which works without JavaScript; a bar on wide ones. -->
			<nav
				id="nav"
				popover="auto"
				aria-label="Main"
				bind:this={nav}
				onpointerleave={() => (over = '')}
				onbeforetoggle={(e) => {
					if (e.newState === 'open') play(nav, { transform: ['translateX(-100%)', 'translateX(0%)'] }, 0.25);
				}}
			>
				<div class="in-drawer">{@render brand()}</div>
				{@render links(explore)}
				{@render links(types)}
				{#if data.user}
					<div class="in-drawer">
						<h2>Your account</h2>
						{@render links(own)}
					</div>
				{/if}
			</nav>
			{#if headerSearch}
				<form action="/search" role="search">
					<input
						type="search"
						name="q"
						maxlength="200"
						aria-label="Search projects"
						placeholder="Search projects"
					/>
				</form>
			{/if}
			<div class="account">
				{#if data.user}
					<a class="inbox" href="/notifications">
						Inbox{#if data.unread}<span class="count">
								{data.unread > 99 ? '99+' : data.unread}<span class="visually-hidden"> unread</span>
							</span>{/if}
					</a>
					<a class="name" href="/dashboard">{data.user.username}</a>
					<form method="POST" action="/signin?/signout"><button>Sign out</button></form>
				{:else if data.owesCode}
					<a class="button" href="/signin/2fa?next={returnTo}">Enter your code</a>
				{:else if !page.url.pathname.startsWith('/signin')}
					<a class="button" href="/signin?next={returnTo}">Sign in</a>
				{/if}
			</div>
		</div>
	</header>

	<div class={['frame', { working }]}>
		{#if working}
			<nav class="side" aria-label="Your account" onpointerleave={() => (over = '')}>
				{@render links(own)}
			</nav>
		{/if}
		<main id="main" tabindex="-1" bind:this={main}>{@render children()}</main>
	</div>

	<footer>
		<div>
			{@render brand()}
			<ul>
				<li><a href="/about">About</a></li>
				<li><a href="/creators">For creators</a></li>
				<li><a href="/legal/content-rules">Content rules</a></li>
				<li><a href="/legal/terms">Terms</a></li>
				<li><a href="/legal/privacy">Privacy</a></li>
			</ul>
			<p>
				ModKitsu is not an official Minecraft product. It is not approved by or associated with Mojang or
				Microsoft.
			</p>
		</div>
	</footer>
</div>
<Toaster />

<style>
	.shell {
		--column: 80rem;
		--gutter: 1rem;
		container-type: inline-size;
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		grid-template-rows: auto 1fr auto;
		min-height: 100dvh;
	}
	.skip {
		position: fixed;
		z-index: 3;
		top: 0.5rem;
		left: 0.5rem;
	}
	.skip:not(:focus) {
		transform: translateY(-4rem);
	}
	ul {
		padding: 0;
		list-style: none;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		color: inherit;
		font-size: 1.25rem;
		font-weight: 600;
		letter-spacing: -0.03em;
		text-decoration: none;
	}

	header {
		z-index: 2;
		background: var(--guide-x) bottom / 100% 1px no-repeat var(--ground);
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.75rem;
		max-width: calc(var(--column) + 2 * var(--gutter));
		min-height: 4.25rem;
		margin-inline: auto;
		padding: 0.6rem var(--gutter);
	}
	.menu {
		margin-inline-start: -0.7rem;
	}
	header [role='search'] {
		flex: 1 1 100%;
		order: 1;
	}
	header [role='search'] input {
		padding-inline: 1.15rem;
		border-color: var(--line);
		border-radius: 99rem;
	}
	.account {
		display: flex;
		align-items: center;
		gap: 0.9rem;
		min-width: 0;
		margin-inline-start: auto;
	}
	.account a:not(.button) {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		min-height: 2.75rem;
		color: inherit;
		text-decoration: none;
	}
	.account a:not(.button):hover {
		text-decoration: underline;
	}
	.count {
		padding: 0 0.5rem;
		border-radius: 99rem;
		background: var(--accent);
		color: var(--on-accent);
		font-size: var(--small);
		font-weight: 600;
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
	}

	/* Entries of either menu. */
	nav li a {
		position: relative;
		isolation: isolate;
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-height: 2.75rem;
		padding: 0 0.9rem;
		border-radius: 99rem;
		color: var(--ink-2);
		text-decoration: none;
		white-space: nowrap;
	}
	nav li a:hover {
		color: var(--ink);
	}
	nav li a[aria-current] {
		color: var(--ink);
		font-weight: 500;
	}
	.glide {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 99rem;
		background: var(--hover);
		transform-origin: left;
	}
	#nav {
		width: min(19rem, 88vw);
		height: 100dvh;
		max-height: none;
		margin: 0;
		padding: 0.9rem 0.75rem 1.5rem;
		border: 0;
		border-inline-end: 1px solid var(--line);
		background: var(--surface);
		color: inherit;
	}
	#nav::backdrop {
		background: rgb(0 0 0 / 0.55);
	}
	#nav .brand {
		min-height: 2.75rem;
		margin-bottom: 0.75rem;
		padding-inline-start: 0.75rem;
	}
	#nav h2 {
		margin: 1.5rem 0 0.35rem;
		padding-inline-start: 0.9rem;
		color: var(--ink-2);
		font-size: var(--small);
		letter-spacing: 0;
	}

	.frame {
		width: 100%;
		max-width: calc(var(--column) + 2 * var(--gutter));
		margin-inline: auto;
		padding: 0.5rem var(--gutter) 5rem;
	}
	main {
		min-width: 0;
		padding-top: 1.5rem;
	}
	main:has(> :global(.home)) {
		padding-top: 0;
	}
	main:focus {
		outline: none;
	}
	.side {
		display: none;
	}
	footer {
		background: var(--guide-x) top / 100% 1px no-repeat;
		color: var(--ink-2);
	}
	footer div {
		display: grid;
		gap: 1.25rem;
		max-width: calc(var(--column) + 2 * var(--gutter));
		margin-inline: auto;
		padding: 2.5rem var(--gutter);
	}
	footer .brand {
		color: var(--ink);
	}
	footer p {
		max-width: 38rem;
		font-size: var(--small);
	}
	footer ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem 1.5rem;
	}
	footer li a {
		display: inline-block;
		padding: 0.3rem 0;
		color: inherit;
		text-decoration: none;
	}
	footer li a:hover {
		color: var(--ink);
		text-decoration: underline;
	}

	@media (max-width: 30rem) {
		.bar {
			gap: 0.5rem;
		}
		.account {
			gap: 0.5rem;
		}
		.account button {
			padding: 0 0.8rem;
		}
		.name {
			display: none !important;
		}
	}
	@media (min-width: 68rem) {
		.shell {
			--gutter: 2rem;
		}
		header {
			position: sticky;
			top: 0;
		}
		.menu,
		.in-drawer {
			display: none;
		}
		.bar {
			flex-wrap: nowrap;
		}
		#nav {
			display: flex;
			position: static;
			width: auto;
			height: auto;
			margin-inline-start: 0.75rem;
			padding: 0;
			overflow: visible;
			border: 0;
			background: none;
		}
		#nav ul {
			display: flex;
		}
		#nav li a :global(svg) {
			display: none;
		}
		header [role='search'] {
			display: none;
			flex: 0 1 17rem;
			order: 0;
			margin-inline-start: auto;
		}
		header [role='search'] + .account {
			margin-inline-start: 0;
		}
		.working {
			display: grid;
			grid-template-columns: 14rem minmax(0, 1fr);
			gap: 3rem;
		}
		.side {
			display: block;
			position: sticky;
			top: 4.25rem;
			align-self: start;
			margin-inline-start: -0.9rem;
			padding-top: 1.75rem;
		}
		/* The guides run down both sides of the public pages, behind the opening panel. */
		.frame:not(.working) {
			background:
				var(--guide-y) calc(var(--gutter) / 2) 0 / 1px 100% no-repeat,
				var(--guide-y) calc(100% - var(--gutter) / 2) 0 / 1px 100% no-repeat;
		}
	}
	/* Between the two widths Explore is the way to search. */
	@media (min-width: 68rem) and (max-width: 77.99rem) {
		header [role='search'] + .account {
			margin-inline-start: auto;
		}
	}
	@media (min-width: 78rem) {
		header [role='search'] {
			display: block;
		}
	}
</style>
