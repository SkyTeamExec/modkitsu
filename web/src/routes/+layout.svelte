<script lang="ts">
	import '@fontsource-variable/rubik';
	import '../app.css';
	import { onNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import Icon, { type IconName } from '#lib/components/Icon.svelte';
	import Logo from '#lib/components/Logo.svelte';
	import Toaster from '#lib/components/Toaster.svelte';
	import { play } from '#lib/motion.ts';
	import { TYPES } from '#lib/content.ts';

	let { data, children } = $props();
	type Entry = { href: string; label: string; icon: IconName };
	const main: Entry[] = [
		{ href: '/', label: 'Home', icon: 'home' },
		{ href: '/search', label: 'Explore', icon: 'search' }
	];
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
	// These two have a search box of their own.
	let headerSearch = $derived(page.url.pathname !== '/' && page.url.pathname !== '/search');
	let returnTo = $derived(encodeURIComponent(page.url.pathname + page.url.search));

	let nav: HTMLElement;
	onNavigate(() => {
		if (nav.matches(':popover-open')) nav.hidePopover();
	});
</script>

{#snippet links(entries: Entry[])}
	<ul>
		{#each entries as { href, label, icon } (href)}
			<li>
				<a {href} aria-current={here === href ? 'page' : here.startsWith(`${href}/`) ? 'true' : undefined}>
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
	<!-- A popover on narrow screens, which works without JavaScript; always shown on wide ones. -->
	<nav
		id="nav"
		popover="auto"
		aria-label="Main"
		bind:this={nav}
		onbeforetoggle={(e) => {
			if (e.newState === 'open') play(nav, { transform: ['translateX(-100%)', 'translateX(0%)'] });
		}}
	>
		{@render brand()}
		{@render links(main)}
		<h2>Browse by type</h2>
		{@render links(types)}
		{#if data.user}
			<h2>Your account</h2>
			{@render links(own)}
		{/if}
	</nav>

	<div class="page">
		<header>
			<button type="button" class="quiet menu" popovertarget="nav" aria-label="Menu">
				<Icon name="menu" />
			</button>
			<div class="narrow-brand">{@render brand()}</div>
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
					<span class="name">{data.user.username}</span>
					<form method="POST" action="/signin?/signout"><button>Sign out</button></form>
				{:else if data.owesCode}
					<a class="button" href="/signin/2fa?next={returnTo}">Enter your code</a>
				{:else if !page.url.pathname.startsWith('/signin')}
					<a class="button" href="/signin?next={returnTo}">Sign in</a>
				{/if}
			</div>
		</header>

		<main id="main" tabindex="-1">{@render children()}</main>

		<footer>
			<p>
				ModKitsu is not an official Minecraft product. It is not approved by or associated with Mojang or
				Microsoft.
			</p>
			<ul>
				<li><a href="/about">About</a></li>
				<li><a href="/creators">For creators</a></li>
				<li><a href="/legal/content-rules">Content rules</a></li>
				<li><a href="/legal/terms">Terms</a></li>
				<li><a href="/legal/privacy">Privacy</a></li>
			</ul>
		</footer>
	</div>
</div>
<Toaster />

<style>
	.shell {
		--sidebar: 14.5rem;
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
		gap: 0.55rem;
		color: inherit;
		font-size: 1.125rem;
		font-weight: 600;
		text-decoration: none;
	}

	nav {
		width: min(17rem, 85vw);
		height: 100dvh;
		max-height: none;
		margin: 0;
		padding: 0 0.75rem 1rem;
		border: 0;
		border-inline-end: 1px solid var(--line);
		background: var(--surface);
		color: inherit;
	}
	nav::backdrop {
		background: rgb(0 0 0 / 0.45);
	}
	nav .brand {
		height: 3.75rem;
		margin-bottom: 0.5rem;
		padding-inline-start: 0.5rem;
	}
	nav h2 {
		margin: 1.25rem 0 0.35rem;
		padding-inline-start: 0.65rem;
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 500;
	}
	nav li a {
		display: flex;
		align-items: center;
		gap: 0.65rem;
		min-height: 2.25rem;
		padding: 0 0.65rem;
		border-radius: var(--radius);
		color: inherit;
		text-decoration: none;
	}
	nav li a:hover {
		background: var(--hover);
	}
	nav li a[aria-current] {
		background: var(--hover);
		box-shadow: inset 3px 0 var(--accent);
		font-weight: 500;
	}

	.page {
		background: var(--ground);
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		grid-template-rows: auto 1fr auto;
		min-height: 100dvh;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.75rem;
		min-height: 3.75rem;
		padding: 0.6rem 1rem;
		border-bottom: 1px solid var(--line);
		background: var(--surface);
	}
	header [role='search'] {
		flex: 1 1 100%;
		order: 1;
	}
	.account {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-width: 0;
		margin-inline-start: auto;
	}
	.inbox {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
		min-height: 2.5rem;
		color: inherit;
	}
	.count {
		padding: 0 0.4rem;
		border-radius: var(--radius);
		background: var(--accent);
		color: var(--on-accent);
		font-size: var(--small);
		font-weight: 600;
	}
	.name {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	main {
		width: 100%;
		max-width: 72rem;
		padding: 1.5rem 1rem 3rem;
	}
	main:focus {
		outline: none;
	}
	footer {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: 0.5rem 2rem;
		padding: 1rem;
		border-top: 1px solid var(--line);
		color: var(--ink-2);
		font-size: var(--small);
	}
	footer ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0 1.25rem;
	}
	footer a {
		display: inline-block;
		padding: 0.2rem 0;
		color: inherit;
	}

	@media (max-width: 27rem) {
		.name {
			display: none;
		}
	}
	@media (min-width: 60rem) {
		.shell {
			display: grid;
			background: var(--surface);
			grid-template-columns: var(--sidebar) minmax(0, 1fr);
		}
		nav {
			display: block;
			position: sticky;
			inset: 0 auto auto 0;
			width: auto;
			border: 0;
		}
		.page {
			border-inline-start: 1px solid var(--line);
		}
		.menu,
		.narrow-brand {
			display: none;
		}
		header,
		main,
		footer {
			padding-inline: 2rem;
		}
		header [role='search'] {
			flex: 0 1 26rem;
			order: 0;
		}
	}
</style>
