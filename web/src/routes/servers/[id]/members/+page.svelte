<script lang="ts">
	import Avatar from '#lib/components/Avatar.svelte';
	import Members from '#lib/components/Members.svelte';
	import { formatAgo } from '#lib/content.ts';
	import { change } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();

	async function answer(id: string, name: string, accept: boolean) {
		const path = `/v1/servers/${data.server.id}/requests/${id}`;
		if (await change(data.csrf, accept ? 'POST' : 'DELETE', path))
			toast(accept ? `${name} can join now` : `${name} was declined`);
	}
</script>

<div class="stack">
	{#if data.requests.length}
		<section class="stack" aria-labelledby="requests">
			<div>
				<h2 id="requests">Asking to join</h2>
				<p class="muted">Whoever you accept becomes a player, who can join and nothing else.</p>
			</div>
			<ul class="panel">
				{#each data.requests as r (r.user_id)}
					{const name = $derived(data.names[r.user_id] ?? r.user_id)}
					<li>
						<Avatar {name} />
						<div class="who">
							<a class="title" href="/users/{name}">{name}</a>
							<span class="muted">Asked {formatAgo(r.created_at)}</span>
						</div>
						{#if data.twoFactor}
							<button class="danger" onclick={() => answer(r.user_id, name, false)}>
								Decline<span class="visually-hidden"> {name}</span>
							</button>
							<button class="primary" onclick={() => answer(r.user_id, name, true)}>
								Accept<span class="visually-hidden"> {name}</span>
							</button>
						{/if}
					</li>
				{/each}
			</ul>
		</section>
	{/if}
	<Members
		title="Members"
		lead="Who may do something with this server."
		base="/v1/servers/{data.server.id}/members"
		csrf={data.csrf}
		twoFactor={data.twoFactor}
		members={data.members}
		names={data.names}
		me={data.me}
	/>
</div>

<style>
	div.stack {
		gap: 2rem;
	}
	section {
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	ul {
		padding: 0.25rem 1rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem 0.9rem;
		padding: 0.75rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.who {
		display: grid;
		flex: 1;
		min-width: 10rem;
	}
	.who .muted {
		font-size: var(--small);
	}
</style>
