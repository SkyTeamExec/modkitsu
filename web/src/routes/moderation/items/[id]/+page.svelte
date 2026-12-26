<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Dependencies from '#lib/components/Dependencies.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Picture from '#lib/components/Picture.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import ReasonField from '#lib/components/ReasonField.svelte';
	import Side from '#lib/components/Side.svelte';
	import { formatBytes, formatDate, newestFirst, TYPES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import type { ReviewItem } from '#lib/server/api.ts';
	import { categoryName } from '#lib/tags.ts';

	let { data, form } = $props();
	let item = $derived(data.item);
	let p = $derived(data.project);
	let v = $derived(data.version);
	let name = $derived(p?.title ?? 'the project');
	let intro = $derived(
		{
			project: 'This project is new. Nobody outside its team sees it until you approve it.',
			version: 'The scan found something in this new version, so it was not published by itself.',
			report: 'Somebody says that something is wrong with this project. It stays online until you act.'
		}[item.kind]
	);

	// What can be decided, and what then happens.
	type Choice = { value: string; label: string; effect: string; reasons: string[] };
	let choices: Choice[] = $derived.by(() => {
		const block = {
			value: 'hide',
			label: 'Block the project',
			effect: 'Nobody but the team sees it any more. The team can appeal, and another moderator answers.',
			reasons: [
				"It copies somebody else's work without permission.",
				'The file does something harmful that the page does not say.',
				'It breaks the content rules.'
			]
		};
		if (item.kind === 'project')
			return [
				{
					value: 'approve',
					label: 'Approve',
					effect: `The project becomes public with ${
						data.others.length ? `its ${data.others.length + 1} versions` : 'this version'
					}. Later versions need only the scan.`,
					reasons: []
				},
				{
					value: 'return',
					label: 'Ask for changes',
					effect: 'The team reads your reason, changes the project and submits it again.',
					reasons: [
						'The description does not say what it does or how to use it.',
						'The file does not start with the versions it names.',
						'The categories or content disclosures do not fit.',
						"Something here looks like somebody else's work. Say where it comes from and that you may use it."
					]
				},
				block
			];
		if (item.kind === 'version')
			return [
				{
					value: 'approve',
					label: 'Publish the version',
					effect: 'Everybody can download it.',
					reasons: []
				},
				{
					value: 'reject',
					label: 'Reject the version',
					effect: 'It is not published. The project and its other versions stay. The team can appeal.',
					reasons: [
						'The scan found code that the page does not explain.',
						'The file does not start with the versions it names.'
					]
				},
				block
			];
		return [
			{ value: 'approve', label: 'Dismiss the report', effect: 'Nothing changes.', reasons: [] },
			...(item.version_id
				? [
						{
							value: 'reject',
							label: 'Take the version down',
							effect: 'Nobody can download this version any more. The team can appeal.',
							reasons: ['The report is right: this version breaks the content rules.']
						}
					]
				: []),
			block
		];
	});
	let decision = $derived(form?.decision ?? '');
	let reason = $derived(form?.reason ?? '');
	let chosen = $derived(choices.find((c) => c.value === decision));

	type File = ReviewItem['files'][number];
	const found = (findings: ReviewItem['findings'], files: File[]) =>
		files.flatMap((f) => findings[f.sha512] ?? []);
	// In two steps: what somebody opened or closed stays when the same data come again.
	let isNew = $derived(item.kind === 'project');
	let describing = $derived(isNew);
	let flagged = $derived(data.others.some((o) => found(o.findings, o.files).length > 0));
	let comparing = $derived(flagged);
	const testing = (version: string | null, file: File) =>
		`/v1/versions/${version}/test-download?sha512=${file.sha512}`;
</script>

<Head title="Review {data.title}" />

{#snippet files(version: string | null, list: File[], findings: ReviewItem['findings'], number: string)}
	<ul class="files">
		{#each list as file (file.sha512)}
			{const warnings = $derived(findings[file.sha512] ?? [])}
			{const blocked = $derived(warnings.some((w) => w.severity === 'malicious'))}
			<li>
				<div>
					<p><strong>{file.filename}</strong> <span class="muted">{formatBytes(file.size_bytes)}</span></p>
					{#if warnings.length}
						<p>{blocked ? 'The scan found a threat:' : 'The scan points at this. It can be harmless:'}</p>
						<ul class="findings">
							{#each warnings as finding, n (n)}
								<li>
									<Badge tone={finding.severity === 'malicious' ? 'bad' : 'warn'}>
										{finding.severity === 'malicious' ? 'Threat' : 'Warning'}
									</Badge>
									<span>
										{finding.detail || finding.rule}
										<small class="muted">{finding.engine}: {finding.rule}</small>
									</span>
								</li>
							{/each}
						</ul>
					{:else}<p class="fine"><Icon name="check" />The scan found nothing.</p>{/if}
				</div>
				{#if blocked}
					<p class="muted">Not offered, for your safety.</p>
				{:else if item.status === 'open' || item.status === 'waiting'}
					<a class="button" href={testing(version, file)} data-sveltekit-reload>
						<Icon name="download" />Download to test<span class="visually-hidden">
							{file.filename} of {number}
						</span>
					</a>
				{/if}
			</li>
		{/each}
	</ul>
{/snippet}

<section class="stack review">
	<header class="stack">
		<div class="row">
			<a class="button" href={data.back}><Icon name="left" />Back to the list</a>
		</div>
		<div class="who">
			<ProjectIcon icon={data.icon} type={p?.type ?? 'mod'} />
			<div>
				<h2>{data.title}</h2>
				<p class="muted">
					{p ? TYPES[p.type].one : 'Project'}, {item.kind === 'report' ? 'reported' : 'submitted'} by {data.by}
					on <time datetime={item.created_at}>{formatDate(item.created_at)}</time>
				</p>
			</div>
		</div>
		<p>{intro}</p>
	</header>

	{#if !data.approvable && item.status !== 'closed'}
		<Notice>
			<p>
				The project or its version could not be loaded, so you cannot see all of it.
				{item.kind === 'report' ? '' : 'You cannot approve it now; reload to try again.'}
			</p>
		</Notice>
	{/if}

	<ol class="steps">
		{#if item.report}
			<li class="panel stack">
				<h3>Read the report</h3>
				<blockquote>{item.report}</blockquote>
			</li>
		{/if}

		{#if p}
			<li class="panel stack">
				<h3>Look at the project</h3>
				<ul class="check">
					<li>Does the page say what it does and how to use it?</li>
					<li>Are the name, texts and pictures their own, or used with permission?</li>
					<li>Do the categories and content disclosures fit?</li>
				</ul>
				<p>
					Not sure? Read the <a href="/legal/content-rules" target="_blank">content rules</a>.
				</p>
				<dl>
					<div>
						<dt>Summary</dt>
						<dd>{p.summary}</dd>
					</div>
					<div>
						<dt>Categories</dt>
						<dd>{p.categories.map(categoryName).join(', ') || 'None'}</dd>
					</div>
					<div>
						<dt>Content disclosures</dt>
						{#each data.disclosures as d (d.id)}
							<dd>{d.name}{d.note ? `: ${d.note}` : ''}</dd>
						{:else}
							<dd>None</dd>
						{/each}
					</div>
					<div>
						<dt>License</dt>
						<dd>{p.license}</dd>
					</div>
				</dl>
				{#if data.gallery.length}
					<ul class="gallery">
						{#each data.gallery as image, n (n)}
							<li><Picture src={image} alt="Gallery image {n + 1}" width={640} height={360} /></li>
						{/each}
					</ul>
				{/if}
				{#if data.body}
					<details bind:open={describing}>
						<summary><Icon name="down" />Description</summary>
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
						<div class="prose">{@html data.body}</div>
					</details>
				{/if}
				<div>
					<a class="button" href="/projects/{p.slug}" target="_blank"><Icon name="open" />Open its page</a>
				</div>
			</li>
		{/if}

		{#if item.files.length || v}
			<li class="panel stack">
				<h3>{item.kind === 'report' ? 'Look at the version' : 'Test the version'}</h3>
				{#if v}
					<dl>
						<div>
							<dt>Version</dt>
							<dd>{v.version_number} ({v.channel})</dd>
						</div>
						<div>
							<dt>Minecraft</dt>
							<dd>{newestFirst(v.game_versions).join(', ')}</dd>
						</div>
						<div>
							<dt>Loaders</dt>
							<dd><Loaders ids={v.loaders} /></dd>
						</div>
						<div>
							<dt>Runs on</dt>
							<dd><Side side={v.side} /></dd>
						</div>
					</dl>
				{/if}
				{@render files(item.version_id, item.files, item.findings, v?.version_number ?? 'this version')}
				{#if item.files.length}
					<p class="muted">
						Try it in a separate game folder or a virtual machine, never in your own world. Test downloads do
						not count as downloads.
					</p>
				{/if}
				{#if v?.dependencies.length}<Dependencies items={v.dependencies} />{/if}
				{#if data.others.length}
					<details bind:open={comparing}>
						<summary>
							<Icon name="down" />{data.others.length === 1
								? 'One more version is published with it'
								: `${data.others.length} more versions are published with it`}
						</summary>
						{#each data.others as other (other.version_id)}
							<h4>{other.number}</h4>
							{@render files(other.version_id, other.files, other.findings, other.number)}
						{/each}
					</details>
				{/if}
				<details>
					<summary><Icon name="down" />Technical details</summary>
					<dl class="wide">
						{#each item.files as file (file.sha512)}
							<div>
								<dt>SHA-512 of {file.filename}</dt>
								<dd><code>{file.sha512}</code></dd>
							</div>
						{/each}
						{#if item.diff}
							<div>
								<dt>New since the last published version</dt>
								<dd>{item.diff.added.map((f) => f.filename).join(', ') || 'Nothing'}</dd>
							</div>
							<div>
								<dt>No longer there</dt>
								<dd>{item.diff.removed.map((f) => f.filename).join(', ') || 'Nothing'}</dd>
							</div>
						{/if}
					</dl>
					{#if data.changelog}
						<h4>What changed</h4>
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
						<div class="prose">{@html data.changelog}</div>
					{/if}
				</details>
			</li>
		{/if}

		<li class="panel stack">
			<h3>Decide</h3>
			{#if item.status === 'closed'}
				<p>This was decided: {item.outcome}.</p>
			{:else if item.status !== 'open'}
				<p>
					{item.kind === 'project'
						? 'No version waits here now. It comes back when the scan of one is done.'
						: item.status === 'waiting'
							? 'This version is decided together with its project.'
							: 'The scan is still running. You can decide once it is done.'}
				</p>
			{:else if data.own}
				<Notice>
					<p>
						{item.kind === 'report' ? 'You wrote this report' : 'You submitted this yourself'}. Another
						moderator must decide.
					</p>
				</Notice>
			{:else}
				<form method="POST" action="?/decide" class="stack" {@attach enhance(submit('Decision saved'))}>
					<input type="hidden" name="kind" value={item.kind} />
					<fieldset>
						<legend class="visually-hidden">Your decision</legend>
						{#each choices as { value, label, effect } (value)}
							<label>
								<input
									type="radio"
									name="decision"
									{value}
									required
									disabled={value === 'approve' && item.kind !== 'report' && !data.approvable}
									bind:group={decision}
								/>
								<span><strong>{label}</strong> <span class="muted">{effect}</span></span>
							</label>
						{/each}
					</fieldset>
					{#if chosen?.reasons.length}
						<div class="quick needs-js" role="group" aria-label="Common reasons">
							{#each chosen.reasons as text (text)}
								<button
									type="button"
									onclick={() => (reason = reason ? `${reason.trimEnd()}\n${text}` : text)}
								>
									{text}
								</button>
							{/each}
						</div>
					{/if}
					<ReasonField
						label={chosen?.value === 'approve' ? 'Note (optional)' : 'Reason'}
						hint={item.kind === 'report' && chosen?.value === 'approve'
							? 'Only moderators read this.'
							: 'The team reads this.'}
						required={!!chosen && chosen.value !== 'approve'}
						problem={form?.problem}
						bind:value={reason}
					/>
					<Problem problem={form?.problem} fields={['invalid_reason']} />
					<div>
						<button
							class={chosen?.value === 'hide' ? 'danger' : 'primary'}
							data-confirm={chosen?.value === 'hide'
								? `Block ${name}? Everybody but its team loses it at once.`
								: undefined}
						>
							{chosen?.label ?? 'Send decision'}
						</button>
					</div>
				</form>
			{/if}
		</li>
	</ol>
</section>

<style>
	.review {
		max-width: 52rem;
	}
	header {
		gap: 0.9rem;
		overflow-wrap: anywhere;
	}
	.who {
		--size: 4rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: center;
		gap: 1rem;
	}
	ul,
	.steps {
		padding: 0;
		list-style: none;
	}
	.steps {
		display: grid;
		gap: 1rem;
		counter-reset: step;
	}
	.steps > li {
		gap: 1rem;
		counter-increment: step;
	}
	h3 {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		font-size: 1.25rem;
	}
	h3::before {
		flex: none;
		width: 2rem;
		height: 2rem;
		border-radius: 0.6rem;
		background: var(--marker);
		font-size: 1rem;
		line-height: 2rem;
		text-align: center;
		content: counter(step);
	}
	h4 {
		margin-block: 1rem 0.25rem;
		font-size: 1rem;
		font-weight: 600;
	}
	summary {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		font-weight: 500;
	}
	summary :global(svg) {
		transition: transform 0.2s;
	}
	details[open] > summary :global(svg) {
		transform: rotate(180deg);
	}
	.check {
		display: grid;
		gap: 0.25rem;
		padding-inline-start: 1.25rem;
		list-style: square;
	}
	blockquote {
		margin: 0;
		padding-inline-start: 1rem;
		border-inline-start: 3px solid var(--line-strong);
		white-space: pre-line;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
		gap: 0.75rem 1.5rem;
	}
	.wide {
		grid-template-columns: minmax(0, 1fr);
		margin-top: 0.75rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	.gallery {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr));
		gap: 0.5rem;
	}
	.gallery :global(img) {
		width: 100%;
		height: auto;
		border-radius: var(--radius);
	}
	.files > li {
		display: grid;
		gap: 0.75rem 1rem;
		padding: 0.75rem 0;
	}
	.files > li > div {
		display: grid;
		gap: 0.4rem;
	}
	.files > li + li {
		border-top: 1px solid var(--line);
	}
	.findings {
		display: grid;
		gap: 0.5rem;
	}
	.findings li {
		display: flex;
		align-items: start;
		gap: 0.6rem;
	}
	small {
		display: block;
	}
	.fine {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		color: var(--ok);
	}
	fieldset {
		display: grid;
		gap: 0.5rem;
	}
	label {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: start;
		gap: 0.75rem;
		padding: 0.85rem 1rem;
		border: 1px solid var(--line-strong);
		border-radius: 0.85rem;
		cursor: pointer;
	}
	label:hover {
		background: var(--hover);
	}
	label:has(:checked) {
		border-color: var(--chosen);
		outline: 1px solid var(--chosen);
	}
	label:has(:disabled) {
		color: var(--ink-2);
		cursor: default;
	}
	label input {
		margin-top: 0.3rem;
	}
	label strong {
		display: block;
	}
	.quick {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.quick button {
		min-height: 2.25rem;
		padding: 0.35rem 0.8rem;
		border-color: var(--line);
		border-radius: 0.6rem;
		font-size: var(--small);
		font-weight: 400;
		text-align: start;
		white-space: normal;
	}
	@container (min-width: 40rem) {
		.files > li {
			grid-template-columns: minmax(0, 1fr) auto;
			align-items: start;
		}
	}
</style>
