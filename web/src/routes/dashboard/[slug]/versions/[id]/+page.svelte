<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Decisions from '#lib/components/Decisions.svelte';
	import Dependencies from '#lib/components/Dependencies.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Upload from '#lib/components/Upload.svelte';
	import { atLeast, formatBytes, loaderName, newestFirst, SIDES, STATUSES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { poll } from '#lib/poll.ts';

	let { data, form } = $props();
	let v = $derived(data.version);
	let status = $derived(STATUSES[v.status] ?? { label: v.status, tone: 'neutral' as const });
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	let appeal = $derived(form && 'appeal' in form ? form.appeal : undefined);
	let editable = $derived(v.status === 'draft' && atLeast(data.role, 'uploader'));
	// Catalog hears of an upload a moment after it is complete.
	let sent = $state<string[]>([]);
	let waiting = $derived(v.status === 'draft' && sent.some((sha) => !v.files.some((f) => f.sha512 === sha)));
	// Catalog also hears of an accepted appeal a moment later.
	let overturned = $derived(v.status === 'rejected' && data.decisions[0]?.decision === 'approved');
	// A person may take days.
	let slow = $derived(v.status === 'in_review' || data.decisions[0]?.appeal === 'open');
	let every = $derived(waiting || v.status === 'scanning' || overturned ? 2000 : slow ? 15_000 : 0);
	$effect(() => {
		if (every) return poll(every);
	});
	const says: Record<string, string> = {
		draft: 'Add the file, then submit the version. Its files are fixed from then on.',
		scanning: 'The files are being scanned. This page updates by itself.',
		in_review: 'The scan is done and a moderator will look at this version. This page updates by itself.',
		published: 'This version passed and can be downloaded.',
		rejected: 'This version was not published. The reason is below.',
		withdrawn: 'This version is no longer offered.'
	};
	const verdicts: Record<string, string> = {
		clean: 'No known threats found',
		suspicious: 'The scan was not conclusive',
		malicious: 'Blocked: a threat was found'
	};
</script>

<svelte:head><title>{v.version_number} of {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack narrow">
	<div class="row">
		<h2>Version {v.version_number}</h2>
		<Badge tone={status.tone}>{status.label}</Badge>
	</div>
	<p role="status">{says[v.status] ?? ''}</p>
	{#if v.status === 'published' && data.project.visibility === 'draft'}
		<p><a class="button primary" href="/dashboard/{data.project.slug}">Next: make the project public</a></p>
	{:else if v.status === 'published' && data.project.visibility !== 'hidden'}
		<p><a href="/projects/{data.project.slug}/download?version={v.id}">See its download page</a></p>
	{/if}

	{#if data.decisions.length}
		<h3>Decisions</h3>
		<Decisions items={data.decisions} problem={appeal?.problem} reason={appeal?.reason} />
	{/if}

	<h3>Files</h3>
	{#if v.files.length}
		<ul class="panel">
			{#each v.files as file (file.sha512)}
				<li>
					<p>
						<strong>{file.filename}</strong> <span class="muted">{formatBytes(file.size_bytes)}</span>
						{#if file.is_primary && v.files.length > 1}<Badge>Main file</Badge>{/if}
					</p>
					{#if v.status !== 'draft'}
						<p class={file.verdict === 'malicious' ? 'error' : 'muted'}>
							{verdicts[file.verdict ?? ''] ?? 'Not scanned yet'}
						</p>
					{/if}
					<p class="hash"><span class="muted">SHA-512</span> <code>{file.sha512}</code></p>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted">No file yet.</p>
	{/if}
	<p role="status" class="muted">{waiting ? 'Adding the file to the version' : ''}</p>

	{#if editable}
		<Upload
			label={v.files.length ? 'Another file' : 'File'}
			hint=".jar, .zip or .mrpack, up to 250 MiB. It goes to quarantine and is offered only after it has passed."
			accept=".jar,.zip,.mrpack"
			fields={{ primary: String(!v.files.length) }}
			onuploaded={(sha512) => (sent = [...sent, sha512])}
		/>
		{#if v.files.length}
			<form method="POST" action="?/submit" class="stack" {@attach enhance(submit('Submitted for review'))}>
				<Problem {problem} />
				<div><button class="primary">Submit for review</button></div>
			</form>
		{/if}
	{/if}

	<h3>Details</h3>
	<dl class="panel">
		<div>
			<dt>Channel</dt>
			<dd>{v.channel}</dd>
		</div>
		<div>
			<dt>Minecraft</dt>
			<dd>{newestFirst(v.game_versions).join(', ')}</dd>
		</div>
		<div>
			<dt>Loaders</dt>
			<dd>{v.loaders.map(loaderName).join(', ')}</dd>
		</div>
		<div>
			<dt>Runs on</dt>
			<dd>{SIDES[v.side]}</dd>
		</div>
	</dl>
	{#if v.dependencies.length}<Dependencies items={v.dependencies} />{/if}
	{#if data.changelog}
		<h3>What changed</h3>
		<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
		<div class="prose">{@html data.changelog}</div>
	{/if}
</section>

<style>
	h3 {
		font-size: 1rem;
		font-weight: 600;
	}
	ul {
		padding-block: 0.25rem;
		list-style: none;
	}
	li {
		padding: 0.75rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.hash {
		font-size: var(--small);
	}
	[role='status']:empty {
		position: absolute;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr));
		gap: 0.75rem 1.5rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
</style>
