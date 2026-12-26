<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Decisions from '#lib/components/Decisions.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, newestFirst, shorten, STATUSES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let p = $derived(data.project);
	let base = $derived(`/dashboard/${p.slug}`);
	let appeal = $derived(form && 'appeal' in form ? form.appeal : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
</script>

<Head title="Manage {p.title}" />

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
{:else if data.changes !== undefined}
	<Notice>
		<p><strong>A moderator asks you to change something.</strong> Your versions are drafts again.</p>
		<p class="said">{data.changes}</p>
		<p>When it is done, submit the versions again.</p>
	</Notice>
{:else if data.reviewing}
	<Notice>
		<p>
			<strong>A moderator will review this project.</strong> It becomes public with the approval. You can still
			edit it and add versions.
		</p>
	</Notice>
{:else if data.ready}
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
	<h2 class="visually-hidden">Versions</h2>
	{#if data.drafts > 1}
		<form method="POST" action="?/submit" class="stack" {@attach enhance(submit('Drafts submitted'))}>
			{#if !data.ready}<Problem {problem} />{/if}
			<div>
				<button
					data-confirm="Submit every draft that has a file? {p.approved
						? 'They are scanned and then published.'
						: 'They are scanned, and published once a moderator has approved the project.'}"
				>
					Submit all drafts
				</button>
			</div>
		</form>
	{/if}
	{#if data.versions.length}
		<Table
			caption="Versions"
			columns={['Version', 'Status', 'Minecraft', 'Loaders', 'Files', 'Published']}
			items={data.versions}
		>
			{#snippet row(v)}
				<td><a href="{base}/versions/{v.id}">{v.version_number}</a></td>
				<td><Badge tone={STATUSES[v.status]?.tone}>{STATUSES[v.status]?.label ?? v.status}</Badge></td>
				<td>{shorten(newestFirst(v.game_versions), 3)}</td>
				<td><Loaders ids={v.loaders} /></td>
				<td>{v.files.length}</td>
				<td>
					{#if v.published_at}<time datetime={v.published_at}>{formatDate(v.published_at)}</time>{:else}<span
							class="muted"
						>
							Not yet
						</span>{/if}
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="No versions yet">
			<p>Add a version and upload its file. We scan it, and a moderator reviews the project once.</p>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</section>

<section class="panel leave">
	<div>
		<h2>Leave the team</h2>
		<p class="muted">You lose access to its drafts. Your share of future earnings goes to an owner.</p>
	</div>
	<form method="POST" action="?/leave" class="stack" {@attach enhance(submit('You left the team'))}>
		<Problem problem={form && 'leave' in form ? form.leave : undefined} />
		<div><button class="danger" data-confirm="Leave the team of {p.title}?">Leave team</button></div>
	</form>
</section>

<style>
	.said {
		white-space: pre-line;
	}
	.leave {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1rem 2rem;
	}
	.leave h2 {
		margin-bottom: 0.25rem;
		font-size: 1.125rem;
	}
</style>
