<script lang="ts">
	import '@fontsource-variable/host-grotesk';
	import '../app.css';
	import { onNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import Icon, { type IconName } from '#lib/components/Icon.svelte';
	import Logo from '#lib/components/Logo.svelte';
	import Overlays from '#lib/components/Overlays.svelte';
	import Sky from '#lib/components/Sky.svelte';
	import Toaster from '#lib/components/Toaster.svelte';
	import Walker from '#lib/fox/Walker.svelte';
	import { fox } from '#lib/fox/home.svelte.ts';
	import { glide, play, pressable } from '#lib/motion.ts';
	import { appear } from '#lib/popup.ts';
	import { switchTheme } from '#lib/theme.ts';
	import { travel } from '#lib/travel.ts';
	import { TYPES } from '#lib/content.ts';

	let { data, children } = $props();
	type Entry = { href: string; label: string; icon: IconName; count?: number };
	const browse: Entry[] = [
		{ href: '/', label: 'Home', icon: 'home' },
		{ href: '/search', label: 'Explore', icon: 'search' },
		{ href: '/charts', label: 'Charts', icon: 'charts' }
	];
	const types: Entry[] = Object.entries(TYPES).map(([type, { many }]) => ({
		href: `/search?type=${type}`,
		label: many,
		icon: type as IconName
	}));
	let own: Entry[] = $derived(
		data.user
			? [
					{ href: '/library', label: 'Library', icon: 'library' },
					{ href: '/notifications', label: 'Inbox', icon: 'inbox', count: data.unread },
					{ href: '/dashboard', label: 'Your projects', icon: 'dashboard' },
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
					{ href: '/admin/revenue', label: 'Share rates', icon: 'settings' }
				] as const)
			: [])
	]);
	let here = $derived.by(() => {
		const type = page.url.searchParams.get('type');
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
	onNavigate(() => {
		for (const open of [you, nav]) if (open?.matches(':popover-open')) open.hidePopover();
	});
	travel(() => main);
	$effect(() => pressable(document.body));
</script>

{#snippet links(entries: Entry[])}
	<ul>
		{#each entries as { href, label, icon, count } (href)}
			<li>
				<a {href} aria-current={current(href)} data-tip={label}>
					{#if current(href)}<span class="marker" {@attach slide}></span>{/if}
					<Icon name={icon} />
					<span class="label">{label}</span>
					{#if count}<span class="count">
							{count > 99 ? '99+' : count}<span class="visually-hidden"> unread</span>
						</span>{/if}
				</a>
			</li>
		{/each}
	</ul>
{/snippet}

<a class="skip button" href="#main">Skip to content</a>
<Sky />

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
	<form action="/search" role="search" aria-label="All projects">
		<Icon name="search" />
		<input
			type="search"
			name="q"
			maxlength="200"
			aria-label="Search projects"
			placeholder="Search projects"
		/>
	</form>
	<div class="entries">
		{@render links(browse)}
		{@render links(types)}
		{#if own.length}{@render links(own)}{/if}
		{#if staff.length}{@render links(staff)}{/if}
	</div>
	<div class="tools">
		<button
			type="button"
			class="needs-js theme"
			aria-label="Switch between light and dark"
			data-tip="Light or dark"
			onclick={(e) => {
				const box = e.currentTarget.getBoundingClientRect();
				void switchTheme(box.left + box.width / 2, box.top + box.height / 2);
			}}
		>
			<span></span>
		</button>
		<button
			type="button"
			class="needs-js quiet foxes"
			aria-label="Fox"
			aria-pressed={fox.out}
			data-tip={fox.out ? 'Send the fox home' : 'Call the fox'}
			onclick={() => fox.toggle()}
		>
			<Icon name="fox" />
		</button>
	</div>
	{#if data.user}
		<button type="button" class="account" popovertarget="you" data-tip="Your account">
			<Avatar name={data.user.display_name || data.user.username} src={data.user.avatar_url} />
			<span class="label">
				<strong>{data.user.display_name || data.user.username}</strong>
				<small>{data.user.username}</small>
			</span>
			<span class="visually-hidden">Your account</span>
		</button>
		<div
			id="you"
			popover="auto"
			class="pop menu"
			bind:this={you}
			ontoggle={(e) => {
				if (e.newState === 'open') appear(you!, nav.querySelector('.account')!);
			}}
		>
			<a class="button" href="/users/{data.user.username}"><Icon name="person" />Your profile</a>
			<a class="button" href="/settings"><Icon name="settings" />Settings</a>
			<form method="POST" action="/signin?/signout"><button><Icon name="leave" />Sign out</button></form>
		</div>
	{:else if data.owesCode}
		<a class="button primary account" href="/signin/2fa?next={returnTo}" data-tip="Enter your code">
			<Icon name="person" /><span class="label">Enter your code</span>
		</a>
	{:else if !page.url.pathname.startsWith('/signin')}
		<a class="button primary account" href="/signin?next={returnTo}" data-tip="Sign in">
			<Icon name="person" /><span class="label">Sign in</span>
		</a>
	{/if}
</nav>

<div class="shell">
	<main id="main" tabindex="-1" bind:this={main}>{@render children()}</main>
	<footer>
		<ul>
			<li><a class="button quiet" href="/about">About</a></li>
			<li><a class="button quiet" href="/creators">For creators</a></li>
			<li><a class="button quiet" href="/help">Help</a></li>
			<li><a class="button quiet" href="/developers">Developers</a></li>
			<li><a class="button quiet" href="/legal/content-rules">Content rules</a></li>
			<li><a class="button quiet" href="/legal/terms">Terms</a></li>
			<li><a class="button quiet" href="/legal/privacy">Privacy</a></li>
		</ul>
		<p>
			ModKitsu is not an official Minecraft product. It is not approved by or associated with Mojang or
			Microsoft.
		</p>
	</footer>
</div>

<div class="dock" role="navigation" aria-label="Shortcuts">
	{#each [...browse, ...(data.user ? own.slice(1, 2) : [])] as { href, label, icon, count } (href)}
		<a {href} aria-current={current(href)}>
			{#if current(href)}<span class="marker" {@attach slideDock}></span>{/if}
			<Icon name={icon} />{label}
			{#if count}<span class="dot"><span class="visually-hidden">{count} unread</span></span>{/if}
		</a>
	{/each}
	<button type="button" class="quiet" popovertarget="nav"><Icon name="menu" />Menu</button>
</div>

<Walker />
<Toaster />
<Overlays />

<style>
	.skip {
		position: fixed;
		z-index: 5;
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
		background: var(--surface);
		color: inherit;
	}
	#nav:popover-open {
		display: flex;
	}
	#nav::backdrop {
		background: rgb(8 12 22 / 0.55);
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		min-height: 2.75rem;
		padding-inline: 0.7rem;
		border-radius: 0.7rem;
		color: inherit;
		font-size: 1.25rem;
		font-weight: 600;
		letter-spacing: -0.03em;
		text-decoration: none;
	}
	[role='search'] {
		position: relative;
	}
	[role='search'] > :global(svg) {
		position: absolute;
		top: 0.95rem;
		left: 0.9rem;
		color: var(--ink-2);
		pointer-events: none;
	}
	[role='search'] input {
		padding-inline-start: 2.4rem;
		border-color: var(--line);
		border-radius: 0.7rem;
		background: var(--ground);
	}
	.entries {
		display: grid;
		align-content: start;
		gap: 0.75rem;
	}
	.entries ul + ul {
		padding-top: 0.75rem;
		border-top: 1px solid var(--line);
	}
	li a:not(.button) {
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
	li a:not(.button) > :global(svg) {
		width: 1.2rem;
		height: 1.2rem;
	}
	li a:not(.button):hover {
		background: var(--hover);
		color: var(--ink);
	}
	li a[aria-current] {
		color: var(--ink);
		font-weight: 500;
	}
	.marker {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 0.7rem;
		background: light-dark(#ffe1cf, #45302c);
		transform-origin: 0 0;
	}
	.count {
		margin-inline-start: auto;
		padding: 0 0.5rem;
		border-radius: 0.4rem;
		background: var(--accent);
		color: var(--on-accent);
		font-size: var(--small);
		font-weight: 600;
	}
	.tools {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-top: auto;
		padding-inline: 0.35rem;
	}
	/* A small piece of the sky, with whichever light is up. */
	.theme {
		justify-content: start;
		width: 3.75rem;
		min-height: 2rem;
		margin-block: 0.375rem;
		padding: 0.2rem;
		border: 0;
		border-radius: 0.6rem;
		background: light-dark(#8cc7e0, #2b3656);
	}
	.theme:hover {
		background: light-dark(#7bbcd8, #35426a);
	}
	.theme span {
		width: 1.4rem;
		height: 1.4rem;
		border-radius: 0.35rem;
		background: light-dark(#ffc46b, #dfe5f2);
		box-shadow: inset -0.35rem -0.35rem 0 light-dark(#ffb040, #b9c3da);
	}
	:global(:root[data-theme='dark']) .theme span {
		transform: translateX(1.95rem);
	}
	@media (prefers-color-scheme: dark) {
		:global(:root[data-theme='']) .theme span {
			transform: translateX(1.95rem);
		}
	}
	.foxes {
		font-size: 1.25rem;
		color: var(--ink-2);
	}
	.foxes[aria-pressed='true'] {
		color: var(--link);
	}
	.account:not(.primary) {
		justify-content: start;
		gap: 0.7rem;
		min-height: 3.25rem;
		padding: 0.4rem 0.6rem;
		border-color: transparent;
		border-radius: 0.8rem;
		text-align: start;
	}
	.account .label {
		display: grid;
		min-width: 0;
		line-height: 1.25;
	}
	.account :is(strong, small) {
		overflow: hidden;
		text-overflow: ellipsis;
		font-weight: 500;
	}
	.account small {
		color: var(--ink-2);
		font-size: 0.8125rem;
		font-weight: 400;
	}

	.shell {
		--column: 76rem;
		--gutter: 1rem;
		container-type: inline-size;
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		grid-template-rows: 1fr auto;
		min-height: 100dvh;
		padding-bottom: 5rem;
	}
	main {
		view-transition-name: page;
		width: 100%;
		min-width: 0;
		max-width: calc(var(--column) + 2 * var(--gutter));
		margin-inline: auto;
		padding: 1.5rem var(--gutter) 5rem;
	}
	main:has(> :global(.home)) {
		padding-top: 0.5rem;
	}
	main:focus {
		outline: none;
	}
	footer {
		display: grid;
		gap: 0.75rem;
		width: 100%;
		max-width: calc(var(--column) + 2 * var(--gutter));
		margin-inline: auto;
		padding: 1.5rem var(--gutter) 2.5rem;
	}
	footer ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem;
		margin-inline-start: -0.7rem;
	}
	footer .button {
		min-height: 2.25rem;
		font-weight: 400;
	}
	footer p {
		max-width: 38rem;
		color: var(--ink);
		font-size: var(--small);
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
		background: var(--surface);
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

	@media (min-width: 48rem) {
		.dock {
			display: none;
		}
		#nav {
			display: flex;
			z-index: 2;
			inset: 0.75rem auto 0.75rem 0.75rem;
			width: 4.5rem;
			height: auto;
			max-height: none;
			padding: 0.75rem;
			overflow: hidden auto;
			scrollbar-width: none;
			border-width: 1px;
			border-radius: 1.25rem;
		}
		.shell {
			--gutter: 1.5rem;
			margin-inline-start: 5.25rem;
			padding-bottom: 3rem;
		}
	}
	/* Icons only; their names come as tooltips. */
	@media (min-width: 48rem) and (max-width: 79.99rem) {
		.label {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		[role='search'] {
			display: none;
		}
		.brand {
			justify-content: center;
			padding: 0;
		}
		li a:not(.button) {
			justify-content: center;
			padding: 0;
		}
		.count {
			position: absolute;
			top: 0;
			right: 0;
			padding: 0 0.3rem;
			font-size: 0.6875rem;
		}
		.tools {
			flex-direction: column;
			padding: 0;
		}
		.theme {
			width: 2.9rem;
		}
		:global(:root[data-theme='dark']) .theme span {
			transform: translateX(1.1rem);
		}
		.account,
		.account:not(.primary) {
			justify-content: center;
			padding: 0;
		}
	}
	@media (min-width: 48rem) and (max-width: 79.99rem) and (prefers-color-scheme: dark) {
		:global(:root[data-theme='']) .theme span {
			transform: translateX(1.1rem);
		}
	}
	@media (min-width: 80rem) {
		#nav {
			width: 16rem;
		}
		.shell {
			--gutter: 2rem;
			margin-inline-start: 16.75rem;
		}
	}
</style>
