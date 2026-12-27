<script lang="ts">
	import { page } from '$app/state';
	import Head from '#lib/components/Head.svelte';
	import Select from '#lib/components/Select.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dependencies from '#lib/components/Dependencies.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Fox from '#lib/components/Fox.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { fox } from '#lib/fox/home.svelte.ts';
	import Side from '#lib/components/Side.svelte';
	import { formatBytes, formatDate, newestFirst } from '#lib/content.ts';
	import { loaderName } from '#lib/tags.ts';

	let { data } = $props();
	let v = $derived(data.version);
	let base = $derived(`/projects/${data.project.slug}`);
	let started = $state('');
	let main = $derived(v?.files.find((file) => file.is_primary) ?? v?.files[0]);
	const direct = (file: { sha512: string }) => `/v1/versions/${v!.id}/download?sha512=${file.sha512}`;
	function start(filename: string) {
		started = filename;
		fox.tell('download');
	}
	// The file is all a build tool gets: what else a project needs is not described to it.
	let gradle = $derived(
		v &&
			`repositories {
    ivy {
        url = "${page.url.origin}/v1/versions"
        patternLayout { artifact "[revision]/download" }
        metadataSources { artifact() }
        content { includeGroup "modkitsu" }
    }
}

dependencies {
    implementation "modkitsu:${data.project.slug}:${v.id}"
}`
	);
	const any = { value: '', label: 'Any' };
	// A project can lack what the visitor filtered for: keep it selectable, so the form says what was asked.
	const withChosen = (values: string[], value: string) =>
		value && !values.includes(value) ? [value, ...values] : values;
	let wish = $derived(
		[
			data.chosen.loader && loaderName(data.chosen.loader),
			data.chosen.game_version && `Minecraft ${data.chosen.game_version}`
		]
			.filter(Boolean)
			.join(' and ')
	);
</script>

<Head
	title="{data.asked ? '' : 'Download '}{data.project.title} {v?.version_number ?? ''}"
	image={data.card}
/>

<section class="stack">
	{#if data.asked}
		<a class="back" href="{base}/versions"><Icon name="back" />All versions</a>
	{:else}
		<div class="panel choose">
			<h2>Download</h2>
			<form class="pick" data-sveltekit-reset="false" onchange={(e) => e.currentTarget.requestSubmit()}>
				<Field label="Minecraft version">
					{#snippet control(attrs)}
						<Select
							name="game_version"
							label="Minecraft version"
							value={data.chosen.game_version}
							options={[
								any,
								...withChosen(data.gameVersions, data.chosen.game_version).map((value) => ({
									value,
									label: value
								}))
							]}
							{...attrs}
						/>
					{/snippet}
				</Field>
				<Field label="Loader">
					{#snippet control(attrs)}
						<Select
							name="loader"
							label="Loader"
							value={data.chosen.loader}
							options={[
								any,
								...withChosen(data.offers, data.chosen.loader).map((value) => ({
									value,
									label: loaderName(value)
								}))
							]}
							{...attrs}
						/>
					{/snippet}
				</Field>
				<button class="no-js">Find version</button>
			</form>
		</div>
	{/if}

	{#if v}
		<header>
			<div>
				<h2>
					{v.version_number}
					<Badge tone={v.channel === 'release' ? 'ok' : 'warn'}>{v.channel}</Badge>
					{#if v.status !== 'published'}<Badge>{v.status.replaceAll('_', ' ')}</Badge>{/if}
				</h2>
				{#if v.published_at}
					<p class="muted">
						Published <time datetime={v.published_at}>{formatDate(v.published_at)}</time>
					</p>
				{/if}
			</div>
			{#if main && v.status === 'published'}
				<a
					class="button primary"
					href={direct(main)}
					data-sveltekit-reload
					onclick={() => start(main.filename)}
				>
					<Icon name="download" />Download<span class="visually-hidden"> {main.filename}</span>
				</a>
			{/if}
		</header>

		<div role="status">
			{#if started}
				<div class="started">
					<Fox pose="carry" />
					<p>{started} is on its way. Your browser shows the progress.</p>
				</div>
			{/if}
		</div>

		<dl class="fits" aria-label="Works with">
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

		<section class="panel">
			<h3>Changes</h3>
			{#if data.changelog}
				<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
				<div class="prose">{@html data.changelog}</div>
			{:else}
				<p class="muted">The team did not write down what changed.</p>
			{/if}
		</section>

		{#if v.dependencies.length}
			<h3>Other projects it needs or works with</h3>
			<Dependencies items={v.dependencies} />
		{/if}

		<h3>{v.files.length === 1 ? 'File' : 'Files'}</h3>
		<ul>
			{#each v.files as file (file.sha512)}
				<li>
					<div class="file">
						<p>
							<strong>{file.filename}</strong> <span class="muted">{formatBytes(file.size_bytes)}</span>
						</p>
						<p class="muted">
							{#if file.verdict === 'clean'}No known threats found
							{:else if file.verdict === 'suspicious' && v.status === 'published'}The scan was not conclusive.
								A moderator reviewed this file.
							{:else if file.verdict === 'malicious'}Blocked: a threat was found
							{:else}Not scanned yet{/if}
						</p>
					</div>
					{#if v.status === 'published' && file !== main}
						<a class="button" href={direct(file)} data-sveltekit-reload onclick={() => start(file.filename)}>
							<Icon name="download" />Download<span class="visually-hidden"> {file.filename}</span>
						</a>
					{/if}
					<div class="hash">
						<p><span class="muted">SHA-512</span> <code>{file.sha512}</code></p>
						<Copy text={file.sha512} what="SHA-512" of="of {file.filename}" />
					</div>
				</li>
			{/each}
		</ul>

		<details class="panel">
			<summary><Icon name="code" />Developer information</summary>
			<dl>
				{#each [['Version ID', v.id], ['Project ID', v.project_id], ['Download address', `${page.url.origin}/v1/versions/${v.id}/download`]] as const as [name, value] (name)}
					<div class="line">
						<dt>{name}</dt>
						<dd><code>{value}</code></dd>
						<dd><Copy text={value} what={name} /></dd>
					</div>
				{/each}
			</dl>
			{#if ['mod', 'plugin'].includes(data.project.type) && main?.filename.endsWith('.jar')}
				<div class="snippet">
					<h4>build.gradle</h4>
					<Copy text={gradle ?? ''} what="Gradle lines" />
				</div>
				<!-- Can be scrolled from the keyboard. -->
				<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
				<pre tabindex="0" aria-label="Lines for build.gradle"><code>{gradle}</code></pre>
				<p class="muted">
					Gradle gets the main file only. Add the projects it needs yourself, and use the configuration of
					your toolchain, such as <code>modImplementation</code>, instead of <code>implementation</code> if it has
					one.
				</p>
			{/if}
		</details>
	{:else if wish}
		<EmptyState title="No version for {wish}">
			<p>Choose another version or loader above, or look at everything the team has published.</p>
			<a class="button" href="{base}/versions">See all versions</a>
		</EmptyState>
	{:else}
		<EmptyState title="Nothing to download yet"><p>The team has not published a version.</p></EmptyState>
	{/if}
</section>

<style>
	.choose {
		display: grid;
		gap: 1rem;
	}
	.pick {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
		align-items: end;
		gap: 0.75rem;
		max-width: 40rem;
	}
	h3 {
		font-size: 1rem;
		font-weight: 600;
	}
	.back {
		display: inline-flex;
		align-items: center;
		justify-self: start;
		gap: 0.4rem;
		min-height: 2.25rem;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	h2 {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem;
		overflow-wrap: anywhere;
	}
	.fits {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
		gap: 0.75rem;
	}
	.fits > div {
		padding: 0.9rem 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	.fits dd {
		margin-top: 0.35rem;
		font-weight: 600;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	.panel h3 {
		margin-bottom: 0.6rem;
	}
	summary {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		font-weight: 600;
		cursor: pointer;
	}
	details dl {
		margin-top: 1rem;
	}
	.line {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: center;
		padding: 0.6rem 0;
		border-top: 1px solid var(--line);
	}
	.line dt {
		grid-column: 1 / -1;
	}
	.snippet {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding-top: 0.9rem;
		border-top: 1px solid var(--line);
	}
	pre {
		margin: 0.6rem 0;
		padding: 1rem;
		overflow-x: auto;
		border-radius: 0.6rem;
		background: var(--ground);
		font-size: var(--small);
	}
	ul {
		padding: 0;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
		overflow-wrap: anywhere;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.75rem 1rem;
		padding: 1rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.hash {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		font-size: var(--small);
	}
	.hash p {
		min-width: 0;
	}
	/* No gap for what is not there yet. */
	[role='status']:not(:has(*)) {
		margin-top: -1.5rem;
	}
	.started {
		display: flex;
		align-items: center;
		gap: 1.25rem;
		transition:
			opacity 0.2s,
			transform 0.2s;
		@starting-style {
			opacity: 0;
			transform: translateY(0.5rem);
		}
	}
	@media (min-width: 40rem) {
		li {
			grid-template-columns: minmax(0, 1fr) auto;
			align-items: center;
		}
		.hash {
			grid-column: 1 / -1;
		}
	}
</style>
