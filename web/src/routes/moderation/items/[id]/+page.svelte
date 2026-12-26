<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Side from '#lib/components/Side.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Dependencies from '#lib/components/Dependencies.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ReasonField from '#lib/components/ReasonField.svelte';
	import { formatBytes, newestFirst } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { categoryName } from '#lib/tags.ts';

	let { data, form } = $props();
	let item = $derived(data.item);
	let report = $derived(item.kind === 'report');
	let title = $derived(data.title);
	let same = $derived(item.diff && !item.diff.added.length && !item.diff.removed.length);
</script>

<Head title="Review {title}" />

{#snippet files(list: { sha512: string; filename: string; size_bytes: number }[])}
	<ul>
		{#each list as file (file.sha512)}<li>
				{file.filename} <span class="muted">{formatBytes(file.size_bytes)}</span>
			</li>{/each}
	</ul>
{/snippet}

<section class="stack narrow">
	<div class="stack head">
		<div class="row">
			<a class="button" href="/moderation"><Icon name="left" />Queue</a>
			{#if data.project}<a class="button" href="/projects/{data.project.slug}">
					<Icon name="open" />Project page
				</a>{/if}
		</div>
		<h2>{title}{data.version ? ` ${data.version.version_number}` : ''}</h2>
		<p class="row">
			<Badge tone={report ? 'warn' : 'neutral'}>{report ? 'Report' : 'Version'}</Badge>
			<span>{report ? 'Reported' : 'Submitted'} by {data.by}</span>
			{#if item.new_creator}<Badge>New creator</Badge>{/if}
		</p>
	</div>

	{#if item.report}
		<h3>What the report says</h3>
		<p class="panel text">{item.report}</p>
	{/if}

	{#if item.files.length}
		<h3>Files and findings</h3>
		<ul class="panel files">
			{#each item.files as file (file.sha512)}
				<li>
					<p><strong>{file.filename}</strong> <span class="muted">{formatBytes(file.size_bytes)}</span></p>
					<p class="hash"><span class="muted">SHA-512</span> <code>{file.sha512}</code></p>
					{#if item.findings[file.sha512]?.length}
						<ul class="findings">
							{#each item.findings[file.sha512] as finding, n (n)}
								<li>
									<Badge tone={finding.severity === 'malicious' ? 'bad' : 'warn'}>{finding.severity}</Badge>
									<strong>{finding.rule}</strong> <span class="muted">{finding.engine}</span>
									<p>{finding.detail}</p>
								</li>
							{/each}
						</ul>
					{:else}
						<p>{item.status === 'scanning' ? 'Not scanned yet' : 'No known threats found'}</p>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if item.diff}
		<h3>Compared with the last published version</h3>
		<div class="panel diff">
			{#if same}<p>The files are the same.</p>{/if}
			{#if item.diff.added.length}
				<div>
					<h4>Added</h4>
					{@render files(item.diff.added)}
				</div>
			{/if}
			{#if item.diff.removed.length}
				<div>
					<h4>Removed</h4>
					{@render files(item.diff.removed)}
				</div>
			{/if}
		</div>
	{/if}

	{#if data.version}
		<h3>Version details</h3>
		<dl class="panel">
			<div>
				<dt>Channel</dt>
				<dd>{data.version.channel}</dd>
			</div>
			<div>
				<dt>Minecraft</dt>
				<dd>{newestFirst(data.version.game_versions).join(', ')}</dd>
			</div>
			<div>
				<dt>Loaders</dt>
				<dd><Loaders ids={data.version.loaders} /></dd>
			</div>
			<div>
				<dt>Runs on</dt>
				<dd><Side side={data.version.side} /></dd>
			</div>
		</dl>
		{#if data.version.dependencies.length}<Dependencies items={data.version.dependencies} />{/if}
		{#if data.changelog}
			<h3>What changed</h3>
			<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
			<div class="prose">{@html data.changelog}</div>
		{/if}
	{/if}

	{#if data.project}
		<h3>Tags of the project</h3>
		<dl class="panel">
			<div>
				<dt>Categories</dt>
				<dd>{data.filed.map(categoryName).join(', ') || 'None'}</dd>
			</div>
			<div>
				<dt>Content disclosures</dt>
				{#each data.disclosures as d (d.id)}
					<dd>{d.name}{d.note ? `: ${d.note}` : ''}</dd>
				{:else}
					<dd>None</dd>
				{/each}
			</div>
		</dl>
		<h3>Project text</h3>
		<p>{data.project.summary}</p>
		<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
		<div class="prose">{@html data.body}</div>
	{/if}

	<h3>Decision</h3>
	{#if !data.approvable && item.status !== 'closed'}
		<Notice>
			<p>
				The project or version could not be loaded, so you cannot see all of it.
				{report ? '' : 'Approval is off; reload to try again.'}
			</p>
		</Notice>
	{/if}
	{#if item.status === 'closed'}
		<p>This item was decided: {item.outcome}.</p>
	{:else if item.status === 'scanning'}
		<p>The scan is still running. The item can be decided once it is done.</p>
	{:else if data.own}
		<Notice>
			<p>{report ? 'You wrote this report' : 'You submitted this version'}. Somebody else must decide.</p>
		</Notice>
	{:else}
		<form method="POST" action="?/decide" class="stack" {@attach enhance(submit('Decision saved'))}>
			<ReasonField
				label="Reason"
				hint={report ? 'The team reads this if you reject or hide.' : 'The team reads this.'}
				value={form?.reason}
				problem={form?.problem}
			/>
			<Problem problem={form?.problem} fields={['invalid_reason']} />
			<div class="row">
				{#if report}
					<button name="decision" value="approve">Dismiss the report</button>
					{#if item.version_id}<button class="danger" name="decision" value="reject">
							Take the version down
						</button>{/if}
				{:else}
					<button class="primary" name="decision" value="approve" disabled={!data.approvable}>
						Approve and publish
					</button>
					<button class="danger" name="decision" value="reject">Reject</button>
				{/if}
				<button
					class="danger"
					name="decision"
					value="hide"
					data-confirm="Hide {data.project?.title ?? 'this project'} from everybody but its team?"
				>
					Hide the project
				</button>
			</div>
		</form>
	{/if}
</section>

<style>
	.head {
		gap: 0.4rem;
		overflow-wrap: anywhere;
	}
	h3 {
		margin-top: 0.5rem;
		font-size: 1rem;
		font-weight: 600;
	}
	h4 {
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 500;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	.files {
		padding: 0.25rem 1.25rem;
	}
	.files > li {
		display: grid;
		gap: 0.5rem;
		padding: 0.9rem 0;
	}
	.files > li + li {
		border-top: 1px solid var(--line);
	}
	.findings {
		display: grid;
		gap: 0.6rem;
	}
	.hash {
		font-size: var(--small);
	}
	.text {
		white-space: pre-line;
	}
	.diff {
		display: grid;
		gap: 0.75rem;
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
