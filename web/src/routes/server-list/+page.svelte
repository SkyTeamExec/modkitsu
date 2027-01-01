<script lang="ts">
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import PlayCard from '#lib/components/PlayCard.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { now } from '#lib/beats.svelte.ts';
	import { change } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let adding = $state(false);
	let proving = $state<(typeof data.items)[number] | null>(null);

	let kinds = $derived(
		(
			[
				['', 'All'],
				['any', 'Any account'],
				['microsoft', 'Microsoft only']
			] as const
		).map(([accounts, text]): [string, string, boolean] => [
			`?${new URLSearchParams({ ...(data.q && { q: data.q }), ...(accounts && { accounts }) })}`,
			text,
			data.accounts === accounts
		])
	);
	const copy = (text: string) => navigator.clipboard.writeText(text).then(() => toast('Copied'));

	async function add(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const tags = String(form.get('tags'))
			.toLowerCase()
			.split(/[\s,]+/)
			.filter(Boolean);
		const done = await change(data.csrf, 'POST', '/v1/listings', {
			name: form.get('name'),
			address: form.get('address'),
			description: form.get('description'),
			tags
		});
		if (done) {
			adding = false;
			toast('Added. Prove the address is yours to get the verified mark.');
		}
	}

	async function prove(method: 'dns' | 'motd') {
		if (await change(data.csrf, 'POST', `/v1/listings/${proving!.id}/verify`, { method })) {
			proving = null;
			toast('Verified');
		}
	}

	const remove = (id: string) =>
		change(data.csrf, 'DELETE', `/v1/listings/${id}`).then((done) => done && toast('Removed'));
	const host = (address: string) => address.replace(/:\d+$/, '');
</script>

<Head
	title="Minecraft server list"
	about="Public Minecraft Java Edition servers that are running now, with who is playing, their mods and one button to join."
/>

<div class="stack">
	<div class="row head">
		<h1>Servers</h1>
		{#if data.signedIn && data.listed}
			<div class="row">
				<a class="button" href={data.mine ? '/server-list' : '/server-list?mine=true'}>
					{data.mine ? 'All servers' : 'Your listings'}
				</a>
				<button class="primary" onclick={() => (adding = true)}><Icon name="plus" />List your server</button>
			</div>
		{/if}
	</div>

	{#if data.closed}
		<EmptyState title="The server list is not open yet">
			<p>It will be switched on later.</p>
		</EmptyState>
	{:else}
		<div class="row head">
			<form method="GET" class="row" role="search">
				{#if data.accounts}<input type="hidden" name="accounts" value={data.accounts} />{/if}
				{#if data.mine}<input type="hidden" name="mine" value="true" />{/if}
				<input
					type="search"
					name="q"
					value={data.q}
					aria-label="Search servers"
					placeholder="Search by name"
				/>
				<button>Search</button>
			</form>
			{#if data.play}
				<Switch label="Accounts that can join" options={kinds} />
			{/if}
		</div>
		{#if data.play}
			{#if data.play.length}
				<ul class="cards">
					{#each data.play as p (p.id)}<PlayCard p={now(p)} href="/play/{p.code}" />{/each}
				</ul>
			{:else}
				<EmptyState
					title={data.q || data.accounts ? 'No server like that is running' : 'No public server is running'}
				>
					<p>
						{data.q || data.accounts
							? 'Try another name or another kind of account.'
							: 'Servers show up here while they run. Make yours public on its page under Servers.'}
					</p>
				</EmptyState>
			{/if}
		{/if}
		{#if data.listed && (data.items.length || !data.play)}
			{#if data.play}
				<div>
					<h2>Hosted elsewhere</h2>
					<p class="muted">Added by their owners. ModKitsu does not know whether they run.</p>
				</div>
			{/if}
			<ul class="stack">
				{#each data.items as l (l.id)}
					<li class="stack panel">
						<div class="row head">
							<h2>{l.name}</h2>
							<span class="muted">{l.verified ? 'Verified by its owner' : 'Not verified'}</span>
						</div>
						{#if l.description}<p class="about">{l.description}</p>{/if}
						{#if l.tags.length}<p class="muted">{l.tags.join(', ')}</p>{/if}
						<div class="row">
							<code>{l.address}</code>
							<button onclick={() => copy(l.address)}>
								<Icon name="copy" />Copy<span class="visually-hidden"> {l.address}</span>
							</button>
							{#if data.mine}
								{#if !l.verified}<button onclick={() => (proving = l)}>Verify</button>{/if}
								<button class="danger" onclick={() => remove(l.id)}>
									Remove<span class="visually-hidden"> {l.name}</span>
								</button>
							{/if}
						</div>
					</li>
				{:else}
					<li class="muted">{data.q ? 'No server has this in its name.' : 'No server is listed yet.'}</li>
				{/each}
			</ul>
			{#if data.next}
				<a
					class="button"
					href="?{new URLSearchParams({ q: data.q, mine: String(data.mine), cursor: data.next })}"
				>
					More servers
				</a>
			{/if}
		{/if}
	{/if}
</div>

<Dialog bind:open={adding} title="List your server">
	<form class="stack" onsubmit={add}>
		<Field label="Name">
			{#snippet control(props)}<input name="name" required maxlength="80" {...props} />{/snippet}
		</Field>
		<Field label="Address" hint="A domain or public IP, with the port if it is not 25565.">
			{#snippet control(props)}<input name="address" required {...props} />{/snippet}
		</Field>
		<Field label="Description">
			{#snippet control(props)}<textarea name="description" maxlength="2000" rows="4" {...props}
				></textarea>{/snippet}
		</Field>
		<Field label="Tags" hint="At most 5, separated by commas: survival, pvp.">
			{#snippet control(props)}<input name="tags" {...props} />{/snippet}
		</Field>
		<div class="row"><button class="primary">Add</button></div>
	</form>
</Dialog>

<Dialog bind:open={() => !!proving, (v) => !v && (proving = null)} title="Verify {proving?.name}">
	{#if proving}
		<div class="stack">
			<p>Show that the server is yours in one of two ways.</p>
			<h3>With a DNS record</h3>
			<p>Add a TXT record named <code>_modkitsu.{host(proving.address)}</code> with this value:</p>
			<pre>modkitsu-verify={proving.verify_code}</pre>
			<div class="row">
				<button onclick={() => copy(`modkitsu-verify=${proving!.verify_code}`)}>Copy</button>
				<button class="primary" onclick={() => prove('dns')}>Check the record</button>
			</div>
			<h3>With the message of the day</h3>
			<p>Put <code>{proving.verify_code}</code> in the server's motd, restart it, then check.</p>
			<div class="row"><button class="primary" onclick={() => prove('motd')}>Check the message</button></div>
		</div>
	{/if}
</Dialog>

<style>
	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 19rem), 1fr));
		gap: 1rem;
	}
	form {
		flex: 1;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	.about {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	input[type='search'] {
		flex: 1;
		min-width: 0;
		max-width: 26rem;
	}
	pre {
		white-space: pre-wrap;
		word-break: break-all;
	}
</style>
