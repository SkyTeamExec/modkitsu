<script lang="ts">
	import Avatar from '#lib/components/Avatar.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Few from '#lib/components/Few.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
	let o = $derived(data.organization);
</script>

<svelte:head>
	<title>{o.name} | ModKitsu</title>
	<meta name="description" content={o.summary || `Projects of ${o.name} on ModKitsu.`} />
</svelte:head>

<div class="stack">
	<header>
		<ProjectIcon icon={data.icon} type="organization" />
		<div>
			<h1>{o.name}</h1>
			{#if o.summary}<p>{o.summary}</p>{/if}
			<p class="muted">Organization since <time datetime={o.created_at}>{formatDate(o.created_at)}</time></p>
		</div>
		{#if data.manages}
			<a class="button" href="/organizations/{o.slug}/settings"><Icon name="settings" />Manage</a>
		{/if}
	</header>

	<section class="panel" aria-labelledby="members">
		<h2 id="members">Members</h2>
		<Few items={data.members} keep={12} label="members" key={(m) => m.id}>
			{#snippet each(m)}
				<a class="member" href="/users/{m.username}">
					<Avatar name={m.name} src={m.avatar_url} />
					<span>{m.name}<small class="muted">{m.role}</small></span>
				</a>
			{/snippet}
		</Few>
	</section>

	<h2>Projects</h2>
	{#if data.projects.length}
		<ProjectList items={data.projects} />
	{:else}
		<EmptyState title="No public projects">
			<p>When {o.name} publishes something, it appears here.</p>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</div>

<style>
	header {
		--size: 7rem;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1.25rem 1.75rem;
		overflow-wrap: anywhere;
	}
	header > div {
		flex: 1;
		min-width: 12rem;
	}
	.panel h2 {
		margin-bottom: 0.9rem;
	}
	.member {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		padding: 0.4rem 0.9rem 0.4rem 0.4rem;
		border-radius: var(--radius);
		color: inherit;
		text-decoration: none;
	}
	.member:hover {
		background: var(--hover);
	}
	.member small {
		display: block;
		font-size: var(--small);
	}
</style>
