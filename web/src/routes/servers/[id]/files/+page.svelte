<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { menu } from '#lib/popup.ts';
	import { change, send, size } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	const EDITABLE = 1024 * 1024;
	// Not worth opening as text; everything else is tried.
	const BINARY = /\.(jar|zip|gz|dat|dat_old|mca|nbt|png|jpe?g|gif|ico|lock|db)$/i;
	let id = $derived(data.server.id);
	let writes = $derived(data.server.permissions?.includes('file.write') ?? false);
	let crumbs = $derived(data.path.split('/').filter(Boolean));
	let entries = $derived(
		[...data.files].sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name))
	);
	const join = (name: string) => [...crumbs, name].join('/');
	const content = (path: string) => `/v1/servers/${id}/files/content?path=${encodeURIComponent(path)}`;
	const folder = (path: string) => `?path=${encodeURIComponent(path)}`;
	const op = (body: object) => change(data.csrf, 'POST', `/v1/servers/${id}/files`, body);

	let editing = $state<{ path: string; text: string } | null>(null);
	type Asking = { title: string; label: string; value: string; done: (value: string) => unknown };
	let asking = $state<Asking | null>(null);
	const ask = (title: string, label: string, value: string, done: Asking['done']) =>
		(asking = { title, label, value, done });
	let doomed = $state<string | null>(null);
	let uploading = $state('');

	async function create(name: string) {
		if (data.files.some((f) => f.name === name)) return toast('There is already something with this name.');
		editing = { path: join(name), text: '' };
		return true;
	}

	async function edit(path: string) {
		const response = await fetch(content(path));
		if (!response.ok) return toast('The file could not be read.');
		const bytes = await response.arrayBuffer();
		try {
			editing = { path, text: new TextDecoder('utf-8', { fatal: true }).decode(bytes) };
		} catch {
			toast('This is not a text file. Download it instead.');
		}
	}

	async function save() {
		const { path, text } = editing!;
		if ((await send(data.csrf, 'PUT', content(path), text)).ok) {
			editing = null;
			toast('Saved. The server reads most settings when it starts.');
			await refreshAll();
		}
	}

	async function upload(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		for (const file of input.files ?? []) {
			uploading = file.name;
			if (!(await send(data.csrf, 'PUT', content(join(file.name)), file)).ok) break;
		}
		uploading = '';
		input.value = '';
		await refreshAll();
	}
</script>

<section class="stack" aria-labelledby="files">
	<div class="row top">
		<h2 id="files">Files</h2>
		{#if writes && !data.problem}
			<div class="row">
				<span role="status" class="muted">{uploading && `Uploading ${uploading}…`}</span>
				<button onclick={() => ask('New file', 'Name', '', (v) => create(v))}>
					<Icon name="plus" />New file
				</button>
				<button onclick={() => ask('New folder', 'Name', '', (v) => op({ op: 'mkdir', path: join(v) }))}>
					<Icon name="folder" />New folder
				</button>
				<label class="button primary">
					<Icon name="upload" />Upload
					<input class="visually-hidden" type="file" multiple onchange={upload} />
				</label>
			</div>
		{/if}
	</div>
	{#if data.problem}
		<Notice tone="bad"><p>{data.problem}</p></Notice>
		<div class="row"><button onclick={() => refreshAll()}>Try again</button></div>
	{:else}
		<div class="panel list">
			<nav class="row" aria-label="Folder">
				<a href={folder('')} aria-current={crumbs.length ? undefined : 'location'}>
					<Icon name="home" />{data.server.name}
				</a>
				{#each crumbs as name, i (i)}<Icon name="right" /><a
						href={folder(crumbs.slice(0, i + 1).join('/'))}
						aria-current={i === crumbs.length - 1 ? 'location' : undefined}
					>
						{name}
					</a>{/each}
			</nav>
			<ul>
				{#each entries as f, i (f.name)}
					{const zip = $derived(f.name.toLowerCase().endsWith('.zip'))}
					{const opens = $derived(!f.dir && !f.link && writes && f.size <= EDITABLE && !BINARY.test(f.name))}
					<li>
						<Icon name={f.dir ? 'folder' : 'code'} />
						{#if f.dir}
							<a class="name title" href={folder(join(f.name))}>{f.name}</a>
						{:else if opens}
							<button class="name" onclick={() => edit(join(f.name))}>{f.name}</button>
						{:else}
							<span class="name">{f.name}{f.link ? ' (link)' : ''}</span>
						{/if}
						<span class="muted size">{f.dir ? '' : size(f.size)}</span>
						<time class="muted when" datetime={f.modified} title={formatDate(f.modified)}>
							{formatAgo(f.modified)}
						</time>
						{#if writes || (!f.dir && !f.link)}
							<button class="quiet" popovertarget="file-{i}" aria-label="Actions for {f.name}">
								<Icon name="more" />
							</button>
							<ul class="pop menu" id="file-{i}" popover="auto" ontoggle={menu}>
								{#if opens}
									<li><button onclick={() => edit(join(f.name))}><Icon name="edit" />Edit</button></li>
								{/if}
								{#if !f.dir && !f.link}
									<li>
										<a class="button" href={content(join(f.name))} download={f.name}>
											<Icon name="download" />Download
										</a>
									</li>
								{/if}
								{#if writes}
									<li>
										<button
											onclick={() =>
												ask(`Rename ${f.name}`, 'New name', f.name, (v) =>
													op({ op: 'rename', path: join(f.name), to: join(v) })
												)}
										>
											<Icon name="edit" />Rename
										</button>
									</li>
									<li>
										{#if zip}
											<button onclick={() => op({ op: 'unzip', path: join(f.name), to: data.path })}>
												<Icon name="modpack" />Extract here
											</button>
										{:else}
											<button
												onclick={() => op({ op: 'zip', paths: [join(f.name)], to: join(`${f.name}.zip`) })}
											>
												<Icon name="modpack" />Compress to a zip
											</button>
										{/if}
									</li>
									<li><button onclick={() => (doomed = f.name)}><Icon name="trash" />Delete</button></li>
								{/if}
							</ul>
						{/if}
					</li>
				{:else}
					<li class="muted">This folder is empty.</li>
				{/each}
			</ul>
		</div>
	{/if}
</section>

<Dialog bind:open={() => !!editing, (v) => !v && (editing = null)} title={editing?.path ?? 'File'}>
	{#if editing}
		<div class="stack">
			<textarea aria-label="Content of the file" rows="22" spellcheck="false" bind:value={editing.text}
			></textarea>
			<div class="answers">
				<button onclick={() => (editing = null)}>Cancel</button>
				<button class="primary" onclick={save}>Save</button>
			</div>
		</div>
	{/if}
</Dialog>

<div class="small">
	<Dialog bind:open={() => !!asking, (v) => !v && (asking = null)} title={asking?.title ?? ''}>
		{#if asking}
			<form
				class="stack"
				onsubmit={async (e) => {
					e.preventDefault();
					if (await asking!.done(asking!.value.trim())) asking = null;
				}}
			>
				<Field label={asking.label}>
					{#snippet control(props)}<input
							required
							pattern="[^\/\\]+"
							{...props}
							bind:value={asking!.value}
						/>{/snippet}
				</Field>
				<div class="answers">
					<button type="button" onclick={() => (asking = null)}>Cancel</button>
					<button class="primary">Save</button>
				</div>
			</form>
		{/if}
	</Dialog>

	<Dialog bind:open={() => !!doomed, (v) => !v && (doomed = null)} title="Delete {doomed}?">
		<div class="stack">
			<p>It is removed from the node for good.</p>
			<div class="answers">
				<button onclick={() => (doomed = null)}>Keep it</button>
				<button
					class="destroy"
					onclick={async () => (await op({ op: 'delete', paths: [join(doomed!)] })) && (doomed = null)}
				>
					Delete
				</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	section {
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.top {
		justify-content: space-between;
	}
	.list {
		padding: 0;
	}
	nav {
		gap: 0.35rem;
		padding: 0.85rem 1rem;
		border-bottom: 1px solid var(--line);
		color: var(--ink-2);
	}
	nav a {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
	}
	[aria-current] {
		color: var(--ink);
		font-weight: 500;
		text-decoration: none;
	}
	.list > ul {
		padding: 0;
		list-style: none;
	}
	.list > ul > li {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) 5rem 8rem 2.75rem;
		align-items: center;
		gap: 0.75rem;
		min-height: 3rem;
		padding: 0.1rem 0.5rem 0.1rem 1rem;
	}
	.list > ul > li > :global(svg) {
		color: var(--ink-2);
	}
	.list > ul > li + li {
		border-top: 1px solid var(--line);
	}
	.list > ul > li:hover {
		background: var(--hover);
	}
	.list > ul > li.muted {
		display: block;
		padding: 1rem;
	}
	.name {
		overflow-wrap: anywhere;
	}
	button.name {
		justify-content: start;
		min-height: 2.5rem;
		padding: 0;
		border: 0;
		border-radius: 0.25rem;
		background: none;
		white-space: normal;
		text-align: start;
	}
	button.name:hover {
		color: var(--link);
	}
	.size,
	.when {
		font-size: var(--small);
		font-variant-numeric: tabular-nums;
		text-align: end;
	}
	textarea {
		height: min(60vh, 36rem);
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
		white-space: pre;
	}
	.small {
		--dialog: 30rem;
	}
	@container (max-width: 40rem) {
		.list > ul > li {
			grid-template-columns: auto minmax(0, 1fr) auto 2.75rem;
		}
		.when {
			display: none;
		}
	}
</style>
