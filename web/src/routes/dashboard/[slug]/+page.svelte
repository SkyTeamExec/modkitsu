<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Decisions from '#lib/components/Decisions.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Table from '#lib/components/Table.svelte';
	import { atLeast, loaderName, newestFirst, shorten, STATUSES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let p = $derived(data.project);
	let base = $derived(`/dashboard/${p.slug}`);
	let appeal = $derived(form && 'appeal' in form ? form.appeal : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	let mayAdd = $derived(atLeast(data.role, 'uploader') && p.visibility !== 'hidden');
	let ready = $derived(
		p.visibility === 'draft' &&
			atLeast(data.role, 'maintainer') &&
			data.versions.some((v) => v.status === 'published')
	);
</script>

<svelte:head><title>Manage {p.title} | ModKitsu</title></svelte:head>

{#if p.visibility === 'hidden'}
	<section class="stack narrow">
		<Notice tone="bad">
			<p>
				<strong>Moderators have hidden this project.</strong> Nobody outside the team can see or download it, and
				no version can be submitted.
			</p>
		</Notice>
		{#if data.decisions}
			<h2>Why it is hidden</h2>
			<Decisions items={data.decisions} problem={appeal?.problem} reason={appeal?.reason} />
		{:else}
			<p>A maintainer or owner of the project can read the reason and appeal.</p>
		{/if}
	</section>
{:else if ready}
	<Notice>
		<form method="POST" action="?/publish" class="stack" {@attach enhance(submit('The project is public'))}>
			<p>
				<strong>A version is published, but the project is still a draft.</strong> Only your team can see it.
			</p>
			<Problem {problem} />
			<div><button class="primary">Make the project public</button></div>
		</form>
	</Notice>
{/if}

<section class="stack">
	<div class="row head">
		<h2>Versions</h2>
		{#if mayAdd && data.versions.length}
			<a class={['button', !ready && 'primary']} href="{base}/versions/new">New version</a>
		{/if}
	</div>
	{#if data.versions.length}
		<Table
			caption="Versions"
			columns={['Version', 'Status', 'Minecraft', 'Loaders', 'Files']}
			items={data.versions}
		>
			{#snippet row(v)}
				<td><a href="{base}/versions/{v.id}">{v.version_number}</a></td>
				<td><Badge tone={STATUSES[v.status]?.tone}>{STATUSES[v.status]?.label ?? v.status}</Badge></td>
				<td>{shorten(newestFirst(v.game_versions), 3)}</td>
				<td>{v.loaders.map(loaderName).join(', ')}</td>
				<td>{v.files.length}</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="No versions yet">
			<p>Add a version and upload its file. We scan it, and a moderator reviews your first ones.</p>
			{#if mayAdd}<a class="button primary" href="{base}/versions/new">New version</a>{/if}
		</EmptyState>
	{/if}
	<Pages next={data.next} first="Newest versions" more="Older versions" />
</section>

<section class="stack narrow leave">
	<h2>Leave the team</h2>
	<p>You lose access to its drafts. Your share of future earnings goes to an owner.</p>
	<form method="POST" action="?/leave" class="stack" {@attach enhance(submit('You left the team'))}>
		<Problem problem={form && 'leave' in form ? form.leave : undefined} />
		<div><button class="danger">Leave team</button></div>
	</form>
</section>

<style>
	.head {
		justify-content: space-between;
	}
	.leave {
		margin-top: 1.25rem;
	}
</style>
