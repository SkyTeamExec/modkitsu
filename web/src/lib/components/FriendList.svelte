<script lang="ts" generics="P extends Person">
	import type { Snippet } from 'svelte';
	import { arranged, inTab, type Person, type Tab } from '#lib/friends.ts';
	import Avatar from './Avatar.svelte';
	import Dialog from './Dialog.svelte';
	import Icon from './Icon.svelte';
	import Pills from './Pills.svelte';
	// Friends, the same on the site and in the launcher, which differ in what can be done with them.
	type Props = {
		people: P[];
		/** The buttons of one person. */
		actions: Snippet<[P]>;
		/** What the dialog that adds one holds. */
		add: Snippet;
		adding: boolean;
		/** What stands beside the button that adds. */
		more?: Snippet;
	};
	let { people, actions, add, more, adding = $bindable() }: Props = $props();
	let tab = $state<Tab>('all');
	let words = $state('');
	let shown = $derived(arranged(people, tab, words));
	const count = (which: Tab) => people.filter((p) => inTab(p, which)).length;
	/** All is in two parts, the others are one. */
	let parts = $derived<[title: string, P[]][]>(
		tab === 'all'
			? [
					['Online', shown.filter((p) => p.online && p.state === 'friend')],
					['Offline', shown.filter((p) => !(p.online && p.state === 'friend'))]
				]
			: [['', shown]]
	);
	const nothing: Record<Tab, string> = {
		all: 'No friends yet. Add somebody you play with by their user name.',
		online: 'Nobody is online right now.',
		offline: 'Nobody is offline.',
		requests: 'No requests waiting, from you or for you.'
	};
</script>

<header>
	<h1>Friends</h1>
	<div class="answers">
		{@render more?.()}
		<button type="button" class="primary needs-js" onclick={() => (adding = true)}>
			<Icon name="plus" />Add friend
		</button>
	</div>
</header>

<div class="tools">
	<Pills
		label="Which friends"
		bind:value={tab}
		options={[
			['all', 'All', count('all')],
			['online', 'Online', count('online')],
			['offline', 'Offline', count('offline')],
			['requests', 'Requests', count('requests')]
		]}
	/>
	{#if people.length > 6}
		<input type="search" aria-label="Search friends" placeholder="Search friends" bind:value={words} />
	{/if}
</div>

{#if shown.length}
	{#each parts as [title, part] (title)}
		{#if part.length}
			{#if title}<h2>{title} ({part.length})</h2>{/if}
			<ul>
				{#each part as p (p.key)}
					<li class={['panel', { online: p.online && p.state === 'friend', asks: p.state === 'asks' }]}>
						<div class="who">
							<span class="face"><Avatar name={p.name || '?'} src={p.avatar} /></span>
							<div>
								{#if p.href}<a class="title" href={p.href}>{p.name}</a>
								{:else}<strong>{p.name || 'Somebody'}</strong>{/if}
								<span>{p.about}</span>
							</div>
						</div>
						{#if p.state !== 'game'}<div class="answers">{@render actions(p)}</div>{/if}
					</li>
				{/each}
			</ul>
		{/if}
	{/each}
{:else}
	<p class="panel none">
		<Icon name="people" />{words.trim() ? 'Nobody of that name here.' : nothing[tab]}
	</p>
{/if}

<div class="small">
	<Dialog bind:open={adding} title="Add a friend">{@render add()}</Dialog>
</div>

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	h2 {
		font-size: 1rem;
		color: var(--ink-2);
	}
	.tools {
		display: grid;
		gap: 0.75rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr));
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-direction: column;
		justify-content: space-between;
		gap: 0.9rem;
		padding: 1rem;
	}
	li.online {
		border-color: var(--ok);
	}
	li.asks {
		border-color: var(--accent);
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.85rem;
		--face: 3rem;
	}
	.who > div {
		display: grid;
		justify-items: start;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.who > div > span {
		color: var(--ink-2);
		font-size: var(--small);
	}
	.face {
		position: relative;
		display: flex;
	}
	.online .face::after {
		content: '';
		position: absolute;
		right: -2px;
		bottom: -2px;
		width: 0.85rem;
		height: 0.85rem;
		border: 2px solid var(--panel);
		border-radius: 50%;
		background: var(--ok);
	}
	.answers {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.5rem;
	}
	.none {
		display: grid;
		justify-items: center;
		gap: 0.6rem;
		padding: 2.5rem 1rem;
		color: var(--ink-2);
		text-align: center;
	}
	.none > :global(svg) {
		width: 2rem;
		height: 2rem;
	}
	.small {
		display: contents;
		--dialog: 28rem;
	}
</style>
