<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Decisions from '#lib/components/Decisions.svelte';
	import Icon, { type IconName } from '#lib/components/Icon.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import { formatDate, newestFirst, shorten, STATUSES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let p = $derived(data.project);
	let base = $derived(`/dashboard/${p.slug}`);
	let appeal = $derived(form && 'appeal' in form ? form.appeal : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	type Version = (typeof data.versions)[number];
	const out = (v: Version) => v.status === 'published' || v.status === 'withdrawn';
	// What still needs somebody comes first.
	let working = $derived(data.versions.filter((v) => !out(v)));
	let released = $derived(data.versions.filter(out));
	const marks: Record<string, IconName> = {
		draft: 'upload',
		scanning: 'search',
		in_review: 'moderation',
		published: 'check',
		rejected: 'close',
		withdrawn: 'minus'
	};
	const next: Record<string, string> = {
		scanning: 'The scan is running',
		in_review: 'Waits for a moderator',
		rejected: 'See the reason'
	};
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

{#snippet list(items: Version[])}
	<ul class="panel">
		{#each items as v (v.id)}
			{let status = $derived(STATUSES[v.status] ?? { label: v.status, tone: 'neutral' as const })}
			<li>
				<span class="mark {status.tone}"><Icon name={marks[v.status] ?? 'mod'} /></span>
				<div class="what">
					<p class="row">
						<a class="title" href="{base}/versions/{v.id}">{v.version_number}</a>
						<Badge tone={status.tone}>{status.label}</Badge>
					</p>
					<p class="muted fits">
						<Loaders ids={v.loaders} keep={3} />
						<span>Minecraft {shorten(newestFirst(v.game_versions), 3)}</span>
					</p>
				</div>
				<p class="muted when">
					{#if v.published_at}<time datetime={v.published_at}>{formatDate(v.published_at)}</time>
					{:else if v.status === 'draft'}{v.files.length ? 'Ready to submit' : 'Needs a file'}
					{:else}{next[v.status] ?? ''}{/if}
				</p>
				<Icon name="right" />
			</li>
		{/each}
	</ul>
{/snippet}

<section class="stack">
	<h2 class="visually-hidden">Versions</h2>
	{#if working.length}
		<div class="group">
			<div class="row">
				<h3>In progress</h3>
				{#if data.drafts > 1}
					<form method="POST" action="?/submit" {@attach enhance(submit('Drafts submitted'))}>
						<button
							data-confirm="Submit every draft that has a file? {p.approved
								? 'They are scanned and then published.'
								: 'They are scanned, and published once a moderator has approved the project.'}"
						>
							Submit all drafts
						</button>
					</form>
				{/if}
			</div>
			{#if !data.ready}<Problem {problem} />{/if}
			{@render list(working)}
		</div>
	{/if}
	{#if released.length}
		<div class="group">
			<div class="row"><h3>Released</h3></div>
			{@render list(released)}
		</div>
	{/if}
	{#if !data.versions.length}
		<EmptyState title="No versions yet">
			<p>Add a version and upload its file. We scan it, and a moderator reviews the project once.</p>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</section>

<section class="leave">
	<div>
		<h2>Leave the team</h2>
		<p class="muted">You lose access to its drafts. Your share of future earnings goes to an owner.</p>
	</div>
	<form method="POST" action="?/leave" class="stack" {@attach enhance(submit('You left the team'))}>
		<Problem problem={form && 'leave' in form ? form.leave : undefined} />
		<div>
			<button data-confirm="Leave the team of {p.title}?" data-action="Leave team">
				<Icon name="leave" />Leave team
			</button>
		</div>
	</form>
</section>

<style>
	.said {
		white-space: pre-line;
	}
	.group {
		display: grid;
		gap: 0.6rem;
	}
	.group > .row {
		justify-content: space-between;
		min-height: 2.75rem;
	}
	h3 {
		font-size: 1.125rem;
		font-weight: 500;
	}
	ul {
		padding: 0.4rem;
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.3rem 1rem;
		padding: 0.8rem 0.75rem;
		border-radius: 0.8rem;
	}
	li:hover {
		background: var(--hover);
	}
	li > :global(svg) {
		grid-area: 1 / 3;
		color: var(--ink-2);
	}
	.what {
		display: grid;
		gap: 0.2rem;
	}
	.title {
		font-size: 1.125rem;
	}
	/* The whole row leads to the version. */
	.title::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: 0.8rem;
	}
	.title:focus-visible {
		outline: none;
	}
	.title:focus-visible::after {
		outline: var(--focus);
		outline-offset: -3px;
	}
	.fits {
		display: flex;
		flex-wrap: wrap;
		gap: 0.1rem 1.1rem;
		font-size: var(--small);
	}
	.when {
		grid-column: 2;
		font-size: var(--small);
	}
	.when:empty {
		display: none;
	}
	.mark {
		display: grid;
		place-items: center;
		width: 2.5rem;
		height: 2.5rem;
		border-radius: 0.7rem;
		background: color-mix(in oklab, var(--tone, var(--ink-2)) 16%, transparent);
		color: var(--tone, var(--ink-2));
	}
	.ok {
		--tone: var(--ok);
	}
	.warn {
		--tone: var(--warn);
	}
	.bad {
		--tone: var(--bad);
	}
	.leave {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1rem 2rem;
		padding-top: 1.5rem;
		border-top: 1px solid var(--line);
	}
	.leave h2 {
		margin-bottom: 0.25rem;
		font-size: 1rem;
	}
	.leave .muted {
		font-size: var(--small);
	}
	@container (min-width: 36rem) {
		li {
			grid-template-columns: auto minmax(0, 1fr) auto auto;
		}
		li > :global(svg) {
			grid-area: auto;
		}
		.when {
			grid-column: auto;
		}
	}
</style>
