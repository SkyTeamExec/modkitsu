<script lang="ts">
	import { enhance } from '$app/forms';
	import { submit } from '#lib/form.ts';
	import type { Decision, Problem as Refusal, Project } from '#lib/server/api.ts';
	import Decisions from './Decisions.svelte';
	import Notice from './Notice.svelte';
	import Problem from './Problem.svelte';
	// What stands between a project and its visitors: the first thing its team should read.
	// The page must have the actions `answers`.
	type State = { decisions?: Decision[]; changes?: string; reviewing: boolean; ready: boolean };
	type Answer = { appeal?: { problem: Refusal; reason: string }; publishing?: Refusal };
	let { project, data, form }: { project: Project; data: State; form: object | null } = $props();
	let answer = $derived<Answer>(form ?? {});
</script>

{#if project.visibility === 'hidden'}
	<section class="stack narrow">
		<Notice tone="bad">
			<p>
				<strong>Moderators have hidden this project.</strong> Nobody outside the team can see or download it, and
				no version can be submitted.
			</p>
		</Notice>
		{#if data.decisions}
			<h2>Why it is hidden</h2>
			<Decisions items={data.decisions} problem={answer.appeal?.problem} reason={answer.appeal?.reason} />
		{:else}
			<p>A maintainer or owner of the project can read the reason and appeal.</p>
		{/if}
	</section>
{:else if data.changes !== undefined}
	<Notice>
		<p><strong>A moderator asks you to change something.</strong> Your versions are drafts again.</p>
		<p class="said">{data.changes}</p>
		<p>When it is done, <a href="/dashboard/{project.slug}/versions">submit the versions again</a>.</p>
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
			<Problem problem={answer.publishing} />
			<div><button class="primary">Make the project public</button></div>
		</form>
	</Notice>
{/if}

<style>
	.said {
		white-space: pre-line;
	}
</style>
