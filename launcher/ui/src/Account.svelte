<script lang="ts">
	import Avatar from '#web/lib/components/Avatar.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { place } from '#web/lib/popup.ts';
	import { enter, enterCode, open, switchTo } from './kit/pages.svelte.ts';
	import Offline from './Offline.svelte';
	import { app, choose, go, joinServer, lookAtLease, microsoft, play, playsOffline } from './state.svelte.ts';
	// The account that is used, and the way to another one. That of ModKitsu plays offline, one of Microsoft online.
	let { narrow }: { narrow: boolean } = $props();
	let menu: HTMLElement;
	let button: HTMLElement;

	let all = $derived(app.players?.all ?? []);
	let player = $derived(all.find((a) => a.uuid === app.players?.active));
	let waiting = $derived(app.accounts.filter((a) => !a.active));
	/** Without a connection nobody knows more of it than the name to play with. */
	let ours = $derived(
		app.me
			? { name: app.me.username, src: app.me.avatar_url }
			: app.lease?.handle
				? { name: app.lease.handle, src: '' }
				: null
	);
	let now = $derived(
		player
			? { name: player.name, src: player.picture, about: 'Plays Minecraft' }
			: ours
				? { ...ours, about: playsOffline() ? 'Plays offline' : 'ModKitsu' }
				: { name: 'No account', src: '', about: 'Sign in' }
	);
	// Another account of ModKitsu, or none, changes what the lease is worth.
	$effect(() => {
		void app.me?.id;
		lookAtLease();
	});
	/** The other accounts would be turned away, after all was downloaded. */
	let onlyMicrosoft = $derived(!!app.asks && 'code' in app.asks && !!app.asks.microsoft);
	const then = (work: () => unknown) => () => {
		menu.hidePopover();
		work();
	};
	/** Plays what waited for an account: with this one, offline for null, or with a new one. */
	async function start(uuid?: string | null) {
		const waits = app.asks;
		await (uuid === undefined ? microsoft() : choose(uuid));
		// The dialog may have been closed while the browser was open.
		if (!waits || app.asks !== waits || (uuid !== null && !app.players?.active)) return;
		app.asks = null;
		if ('code' in waits) joinServer(waits);
		else play(waits.id, waits.world);
	}
</script>

{#if app.me && app.owesCode}
	<button type="button" class="code" title={narrow ? 'Enter your code' : undefined} onclick={enterCode}>
		<Icon name="moderation" /><span class={{ 'visually-hidden': narrow }}>Enter your code</span>
	</button>
{/if}
<button
	type="button"
	class="player"
	popovertarget="account"
	title={narrow ? `Account: ${now.name}` : undefined}
	bind:this={button}
>
	<Avatar name={now.name} src={now.src} />
	<span class="words"><b>{now.name}</b><small>{now.about}</small></span>
	<Icon name="more" />
</button>
<div
	id="account"
	popover="auto"
	class="pop menu"
	bind:this={menu}
	ontoggle={(e) => e.newState === 'open' && place(menu, button, { stretch: true })}
>
	{#if ours || all.length || waiting.length}
		<div role="group" aria-label="Account in use">
			{#if ours}
				{const about = $derived(playsOffline() ? 'ModKitsu, plays offline' : 'ModKitsu')}
				{@render one(ours.name, ours.src, about, !player, () => choose(null))}
			{/if}
			{#each waiting as w (w.id)}
				{@render one(w.username, w.avatar_url, 'ModKitsu, switch to it', false, () => switchTo(w.id))}
			{/each}
			{#each all as a (a.uuid)}
				{@render one(a.name, a.picture, 'Microsoft, plays Minecraft', a === player, () => choose(a.uuid))}
			{/each}
		</div>
		<hr />
	{/if}
	{#if app.me}
		{const { username } = $derived(app.me)}
		<button type="button" onclick={then(() => open(`/users/${username}`, { fresh: true }))}>
			<Icon name="person" />Your profile
		</button>
		<button type="button" onclick={then(() => open('/settings', { fresh: true }))}>
			<Icon name="edit" />Edit profile and account
		</button>
		<button type="button" onclick={then(() => open('/revenue', { fresh: true }))}>
			<Icon name="revenue" />Revenue
		</button>
		<button type="button" disabled={app.busy.site} onclick={then(enter)}>
			<Icon name="plus" />{app.busy.site ? 'Go on in your browser' : 'Add a ModKitsu account'}
		</button>
	{:else}
		<button type="button" disabled={app.busy.site} onclick={then(enter)}>
			<Icon name="fox" />{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
		</button>
	{/if}
	{#if app.players?.ready}
		<button type="button" disabled={app.busy['sign in']} onclick={then(microsoft)}>
			<Icon name="plus" />{app.busy['sign in'] ? 'Go on in your browser' : 'Add a Microsoft account'}
		</button>
	{/if}
	<button type="button" onclick={then(() => go({ page: 'settings' }))}>
		<Icon name="settings" />Manage accounts
	</button>
</div>

{#snippet one(name: string, src: string, about: string, on: boolean, use: () => unknown)}
	<button type="button" class="one" aria-pressed={on} onclick={then(use)}>
		<Avatar {name} {src} />
		<span class="words"><b>{name}</b><small>{about}</small></span>
		{#if on}<Icon name="check" />{/if}
	</button>
{/snippet}

<div class="narrow">
	<Dialog
		bind:open={() => !!app.asks, (open) => open || (app.asks = null)}
		title={all.length ? 'Who plays?' : 'To play, add your Minecraft'}
	>
		<div class="stack">
			{#if onlyMicrosoft}<p>This server only lets Microsoft accounts in.</p>{/if}
			<p>
				Minecraft: Java Edition starts with a Microsoft account that owns it, or offline next to one, with the
				name of your ModKitsu account.
			</p>
			{#each all as a (a.uuid)}
				<button type="button" class="one" disabled={app.busy.account} onclick={() => start(a.uuid)}>
					<Avatar name={a.name} src={a.picture} /><span class="words"><b>Play as {a.name}</b></span><Icon
						name="play"
					/>
				</button>
			{/each}
			{#if app.players?.ready}
				<div class="answers">
					<button
						type="button"
						class={{ primary: !all.length }}
						disabled={app.busy['sign in']}
						onclick={() => start()}
					>
						{#if app.busy['sign in']}Go on in your browser
						{:else if all.length}Add another account{:else}Sign in with Microsoft{/if}
					</button>
				</div>
			{:else}<p class="muted">Not possible yet: this build is not registered with Microsoft.</p>{/if}
			{#if !onlyMicrosoft}
				<hr />
				<h3>Play offline</h3>
				<Offline play={() => start(null)} />
			{/if}
			{#if app.problem}<p class="problem" role="alert">{app.problem}</p>{/if}
		</div>
	</Dialog>
</div>

<style>
	.code {
		width: 100%;
		border-color: var(--accent);
	}
	.player,
	.one {
		justify-content: start;
		gap: 0.8rem;
		width: 100%;
		min-height: 3.25rem;
		padding-inline: 0.5rem;
		text-align: start;
	}
	.player {
		border: 0;
		border-radius: 0.7rem;
		background: none;
		font-weight: 400;
	}
	.player:hover,
	.player:has(+ :popover-open) {
		background: var(--hover);
	}
	.words {
		display: grid;
		flex: 1;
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
	#account {
		max-width: 20rem;
	}
	#account .one {
		padding-inline: 0.5rem;
	}
	.one[aria-pressed='true'] {
		background: var(--marker);
	}
	hr {
		margin: 0.35rem 0.5rem;
		border: 0;
		border-top: 1px solid var(--line);
	}
	.narrow {
		display: contents;
		--dialog: 30rem;
	}
	.problem {
		color: var(--bad);
	}
	@media (max-width: 52rem) {
		.player {
			justify-content: center;
		}
		.player > .words {
			position: absolute;
			width: 1px;
			height: 1px;
			clip-path: inset(50%);
		}
		.player > :global(svg) {
			display: none;
		}
	}
</style>
