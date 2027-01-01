<script lang="ts">
	import { flushSync } from 'svelte';
	import { goto, refreshAll } from '$app/navigation';
	import { SvelteSet } from 'svelte/reactivity';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { freeName, join, opens, parent, within } from '#lib/files.ts';
	import { change, send, size } from '#lib/fleet.ts';
	import { place } from '#lib/popup.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	type Entry = (typeof data.files)[number];
	let id = $derived(data.server.id);
	let here = $derived(data.path);
	let writes = $derived(data.server.permissions?.includes('file.write') ?? false);
	let crumbs = $derived(here.split('/').filter(Boolean));
	const content = (path: string) => `/v1/servers/${id}/files/content?path=${encodeURIComponent(path)}`;
	const folder = (path: string) => `?path=${encodeURIComponent(path)}`;
	const files = (body: object) => [data.csrf, 'POST', `/v1/servers/${id}/files`, body] as const;
	const op = (body: object) => change(...files(body));

	const COLUMNS = [
		['name', 'Name'],
		['size', 'Size'],
		['modified', 'Changed']
	] as const;
	let sort = $state<{ by: (typeof COLUMNS)[number][0]; down: boolean }>({ by: 'name', down: false });
	// Folders stay on top, however the rest is sorted.
	let entries = $derived(
		[...data.files].sort((a, b) => {
			const by =
				sort.by === 'size'
					? a.size - b.size
					: sort.by === 'modified'
						? a.modified.localeCompare(b.modified)
						: 0;
			const order = by || a.name.localeCompare(b.name, undefined, { numeric: true });
			return Number(b.dir) - Number(a.dir) || (sort.down ? -order : order);
		})
	);

	// What is chosen, which another folder starts afresh.
	let names = $derived.by(() => {
		void [id, here];
		return new SvelteSet<string>();
	});
	let chosen = $derived(entries.filter((f) => names.has(f.name)));
	let one = $derived(chosen.length === 1 ? chosen[0] : undefined);
	/** Where a range begins. */
	let first = '';
	function pick(name: string, e?: { ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }) {
		const from = entries.findIndex((f) => f.name === first);
		const to = entries.findIndex((f) => f.name === name);
		if (e?.shiftKey && from >= 0) {
			names.clear();
			for (const f of entries.slice(Math.min(from, to), Math.max(from, to) + 1)) names.add(f.name);
			return;
		}
		first = name;
		if (e?.ctrlKey || e?.metaKey) return void (names.delete(name) || names.add(name));
		names.clear();
		names.add(name);
	}
	const all = () => entries.forEach((f) => names.add(f.name));

	/** What waits to be pasted, here or in another folder. */
	let held = $state.raw<{ server: string; from: string; cut: boolean; items: Entry[] } | null>(null);
	let ready = $derived(held?.server === id ? held : null);
	function hold(cut: boolean, items = chosen) {
		if (!items.length) return;
		held = { server: id, from: here, cut, items };
		toast(`${items.length === 1 ? items[0]!.name : `${items.length} items`} ${cut ? 'cut' : 'copied'}`);
	}
	let busy = $state('');
	/** Puts things of one folder into another. `taken` are the names that are there. */
	async function put(from: string, items: Entry[], to: string, cut: boolean, taken: string[]) {
		if (cut && from === to) return true;
		const inside = items.find((f) => f.dir && within(to, join(from, f.name)));
		if (inside) {
			toast(`${inside.name} cannot be put into itself.`);
			return false;
		}
		let done = true;
		for (const f of items) {
			busy = `${cut ? 'Moving' : 'Copying'} ${f.name}…`;
			const name = cut ? f.name : freeName(f.name, taken, f.dir);
			taken.push(name);
			const body = { op: cut ? 'rename' : 'copy', path: join(from, f.name), to: join(to, name) };
			if (!(await send(...files(body))).ok) {
				done = false;
				break;
			}
		}
		busy = '';
		await refreshAll();
		return done;
	}
	async function paste() {
		if (!ready || !writes) return;
		const { from, items, cut } = ready;
		const done = await put(
			from,
			items,
			here,
			cut,
			data.files.map((f) => f.name)
		);
		if (done && cut) held = null;
	}

	/** The open file, and what it was when it was read. */
	let editing = $state<{ path: string; text: string; was: string } | null>(null);
	let leaving = $state.raw<{ path: string; text: string; was: string } | null>(null);
	type Asking = { title: string; label: string; value: string; done: (value: string) => unknown };
	let asking = $state<Asking | null>(null);
	const ask = (title: string, label: string, value: string, done: Asking['done']) =>
		(asking = { title, label, value, done });
	let doomed = $state.raw<string[]>([]);
	let replacing = $state.raw<File[]>([]);

	function create(name: string) {
		if (data.files.some((f) => f.name === name)) return toast('There is already something with this name.');
		editing = { path: join(here, name), text: '', was: '\0' };
		return true;
	}
	const newFile = () => ask('New file', 'Name', '', create);
	const newFolder = () => ask('New folder', 'Name', '', (v) => op({ op: 'mkdir', path: join(here, v) }));
	const rename = (f: Entry) =>
		ask(
			`Rename ${f.name}`,
			'New name',
			f.name,
			(v) => v === f.name || op({ op: 'rename', path: join(here, f.name), to: join(here, v) })
		);
	const zip = (items: Entry[]) => {
		const name = `${items.length === 1 ? items[0]!.name : crumbs.at(-1) || 'files'}.zip`;
		const to = freeName(
			name,
			data.files.map((f) => f.name)
		);
		return op({ op: 'zip', paths: items.map((f) => join(here, f.name)), to: join(here, to) });
	};

	async function edit(path: string) {
		const response = await fetch(content(path)).catch(() => undefined);
		if (!response?.ok) return toast('The file could not be read.');
		const bytes = await response.arrayBuffer();
		try {
			const text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
			editing = { path, text, was: text };
		} catch {
			toast('This is not a text file. Download it instead.');
		}
	}
	/** As a double click does it. */
	function open(f: Entry) {
		if (f.dir) void goto(folder(join(here, f.name)));
		else if (opens(f)) void edit(join(here, f.name));
		else toast('Only text files open here. Download it to see it.');
	}
	async function save(file: { path: string; text: string }) {
		const { path, text } = file;
		if (!(await send(data.csrf, 'PUT', content(path), text)).ok) return false;
		if (editing?.path === path) editing.was = text;
		toast('Saved. The server reads most settings when it starts.');
		await refreshAll();
		return true;
	}
	/** What was not saved is asked about once the window is closed. */
	function shut() {
		if (writes && editing && editing.text !== editing.was) leaving = $state.snapshot(editing);
		editing = null;
	}

	async function upload(list: File[]) {
		replacing = [];
		for (const file of list) {
			busy = `Uploading ${file.name}…`;
			if (!(await send(data.csrf, 'PUT', content(join(here, file.name)), file)).ok) break;
		}
		busy = '';
		await refreshAll();
	}
	/** Asks first if something would be lost. */
	function take(list: File[]) {
		if (list.some((file) => data.files.some((f) => f.name === file.name))) replacing = list;
		else void upload(list);
	}

	let panel = $state<HTMLElement>();
	let menu = $state<HTMLElement>();
	let input = $state<HTMLInputElement>();
	/** Opens the menu for what is chosen: at the pointer, or at the button of an entry. */
	function show(e: MouseEvent, f?: Entry) {
		e.preventDefault();
		e.stopPropagation();
		if (!f) names.clear();
		else if (!names.has(f.name)) pick(f.name);
		const button = e.type === 'click' ? (e.currentTarget as Element) : undefined;
		const box = (e.target as Element).getBoundingClientRect();
		// From the keyboard there is no pointer.
		const at =
			button ?? (e.clientX || e.clientY ? { x: e.clientX, y: e.clientY } : { x: box.left, y: box.bottom });
		const now = () => {
			flushSync(); // it is placed by its height, so what it offers has to be in it
			if (menu!.matches(':popover-open')) menu!.hidePopover();
			menu!.showPopover();
			place(menu!, at, { end: !!button });
			menu!.querySelector<HTMLElement>('a, button')?.focus({ preventScroll: true });
		};
		// While the button of the mouse is down, letting go of it would close the menu again.
		if (e.buttons) addEventListener('pointerup', () => setTimeout(now), { once: true });
		else now();
	}
	function walk(e: KeyboardEvent) {
		const list = [...menu!.querySelectorAll<HTMLElement>('a, button')];
		const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
		if (!by) return;
		e.preventDefault();
		list.at((list.indexOf(document.activeElement as HTMLElement) + by + list.length) % list.length)!.focus();
	}

	function keys(e: KeyboardEvent) {
		const on = e.target as Element;
		if (data.problem || e.defaultPrevented || document.querySelector('dialog[open]')) return;
		// A click on a row leaves the focus with what is around the panel.
		if (!panel || !(panel.contains(on) || on.contains(panel))) return;
		if (on.closest('input:not([type=checkbox]), [popover]')) return;
		const under = entries.find((f) => f.name === on.closest<HTMLElement>('[data-name]')?.dataset.name);
		const items = chosen.length ? chosen : under ? [under] : [];
		const key = `${e.ctrlKey || e.metaKey ? 'Ctrl+' : ''}${e.altKey ? 'Alt+' : ''}${e.key.length === 1 ? e.key.toLowerCase() : e.key}`;
		const step = { ArrowDown: 1, ArrowUp: -1 }[key];
		const does = step
			? () => {
					const now = entries.indexOf(under!);
					const next = entries[Math.min(entries.length - 1, Math.max(0, now + step))];
					if (!next) return;
					pick(next.name, e);
					panel!.querySelector<HTMLElement>(`[data-name="${CSS.escape(next.name)}"] .name`)?.focus();
				}
			: {
					'Ctrl+a': all,
					Escape: names.size ? () => names.clear() : undefined,
					Backspace: here ? () => goto(folder(parent(here))) : undefined,
					'Alt+ArrowUp': here ? () => goto(folder(parent(here))) : undefined,
					...(writes && {
						// Words that are marked on the page are copied as ever.
						'Ctrl+c': getSelection()?.toString() ? undefined : () => hold(false, items),
						'Ctrl+x': () => hold(true, items),
						'Ctrl+v': ready ? paste : undefined,
						F2: items.length === 1 ? () => rename(items[0]!) : undefined,
						Delete: items.length ? () => (doomed = items.map((f) => f.name)) : undefined
					})
				}[key];
		if (!does) return;
		e.preventDefault();
		void does();
	}

	/** What is being dragged, and the folder below it. */
	let dragged = $state.raw<Entry[]>([]);
	let over = $state<string | null>(null);
	const outside = (e: DragEvent) => writes && !dragged.length && !!e.dataTransfer?.types.includes('Files');
	const target = (path: string) => ({
		ondragover: (e: DragEvent) => {
			if (!dragged.length || path === here || dragged.some((f) => within(path, join(here, f.name)))) return;
			e.preventDefault();
			over = path;
		},
		ondragleave: () => (over = null),
		ondrop: (e: DragEvent) => {
			if (!dragged.length) return;
			e.preventDefault();
			void put(here, dragged, path, true, []);
			dragged = [];
			over = null;
		}
	});
	function drop(e: DragEvent) {
		if (!outside(e)) return;
		e.preventDefault();
		over = null;
		const list = [...e.dataTransfer!.items].flatMap((i) =>
			i.webkitGetAsEntry()?.isDirectory ? [] : (i.getAsFile() ?? [])
		);
		if (list.length < e.dataTransfer!.items.length)
			toast('A folder is uploaded as a zip, which you extract here.');
		if (list.length) take(list);
	}
</script>

<svelte:window onkeydown={keys} />

{#snippet tool(
	icon: 'cut' | 'copy' | 'paste' | 'edit' | 'trash',
	label: string,
	on: boolean,
	does: () => unknown
)}
	<button class="quiet" disabled={!on} onclick={does}><Icon name={icon} />{label}</button>
{/snippet}

<section class="stack" aria-labelledby="files">
	<div class="row top">
		<h2 id="files">Files</h2>
		{#if writes && !data.problem}
			<div class="row">
				<button onclick={newFile}><Icon name="plus" />New file</button>
				<button onclick={newFolder}><Icon name="folder" />New folder</button>
				<label class="button primary">
					<Icon name="upload" />Upload
					<input
						class="visually-hidden"
						type="file"
						multiple
						bind:this={input}
						onchange={(e) => {
							take([...(e.currentTarget.files ?? [])]);
							e.currentTarget.value = '';
						}}
					/>
				</label>
			</div>
		{/if}
	</div>
	{#if data.problem}
		<Notice tone="bad"><p>{data.problem}</p></Notice>
		<div class="row">
			{#if here}<a class="button" href={folder(parent(here))}><Icon name="left" />Back</a>{/if}
			<button onclick={() => refreshAll()}>Try again</button>
		</div>
	{:else}
		<!-- The menu and dropping files are shortcuts: buttons do the same. -->
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class={['panel', 'list', { drop: over === '\0' }]}
			bind:this={panel}
			oncontextmenu={(e) => show(e)}
			ondragover={(e) => {
				if (!outside(e)) return;
				e.preventDefault();
				over = '\0';
			}}
			ondragleave={() => (over = null)}
			ondrop={drop}
		>
			<nav aria-label="Folder">
				{#if here}
					<a
						class="button quiet"
						href={folder(parent(here))}
						aria-label="Up one folder"
						data-tip="Up one folder"
					>
						<Icon name="left" />
					</a>
				{/if}
				<a
					href={folder('')}
					aria-current={here ? undefined : 'location'}
					class={{ over: over === '' }}
					{...target('')}
				>
					<Icon name="home" />{data.server.name}
				</a>
				{#each crumbs as name, i (i)}
					{const path = $derived(crumbs.slice(0, i + 1).join('/'))}
					<Icon name="right" /><a
						href={folder(path)}
						aria-current={path === here ? 'location' : undefined}
						class={{ over: over === path }}
						{...target(path)}
					>
						{name}
					</a>
				{/each}
			</nav>
			{#if writes}
				<div class="tools" role="group" aria-label="With what is chosen">
					{@render tool('cut', 'Cut', !!chosen.length, () => hold(true))}
					{@render tool('copy', 'Copy', !!chosen.length, () => hold(false))}
					{@render tool('paste', 'Paste', !!ready, paste)}
					{@render tool('edit', 'Rename', !!one, () => rename(one!))}
					{@render tool('trash', 'Delete', !!chosen.length, () => (doomed = chosen.map((f) => f.name)))}
					<span role="status" class="muted">
						{busy || (chosen.length ? `${chosen.length} selected` : '')}
					</span>
				</div>
			{/if}
			<div class="line head">
				<input
					type="checkbox"
					aria-label="Select everything"
					checked={!!entries.length && chosen.length === entries.length}
					indeterminate={!!chosen.length && chosen.length < entries.length}
					onchange={(e) => (e.currentTarget.checked ? all() : names.clear())}
				/>
				<span></span>
				{#each COLUMNS as [by, label] (by)}
					<button
						class={by}
						aria-label="{label}, {sort.by !== by ? 'sort' : sort.down ? 'sorted down' : 'sorted up'}"
						onclick={() => (sort = { by, down: sort.by === by && !sort.down })}
					>
						{label}{#if sort.by === by}<span class={{ flip: !sort.down }}><Icon name="down" /></span>{/if}
					</button>
				{/each}
				<span></span>
			</div>
			<ul>
				{#if here}
					<li class={['line', { over: over === parent(here) }]} {...target(parent(here))}>
						<span></span>
						<Icon name="folder" />
						<a class="name title" href={folder(parent(here))}>
							<span class="muted">Up to {crumbs.at(-2) ?? data.server.name}</span>
						</a>
					</li>
				{/if}
				{#each entries as f (f.name)}
					{const path = $derived(join(here, f.name))}
					<!-- The box chooses it from the keyboard, and its name opens it. -->
					<li
						data-name={f.name}
						class={[
							'line',
							{
								chosen: names.has(f.name),
								gone: ready?.cut && ready.from === here && ready.items.some((x) => x.name === f.name),
								over: f.dir && over === path
							}
						]}
						draggable={writes}
						ondragstart={(e) => {
							if (!names.has(f.name)) pick(f.name);
							dragged = chosen;
							e.dataTransfer!.effectAllowed = 'move';
							e.dataTransfer!.setData('text/plain', chosen.map((x) => x.name).join('\n'));
						}}
						ondragend={() => {
							dragged = [];
							over = null;
						}}
						{...f.dir ? target(path) : {}}
						oncontextmenu={(e) => show(e, f)}
						onclick={(e) => (e.target as Element).closest('a, button, input') || pick(f.name, e)}
						ondblclick={(e) => (e.target as Element).closest('a, button, input') || open(f)}
					>
						<input
							type="checkbox"
							aria-label="Select {f.name}"
							checked={names.has(f.name)}
							onclick={(e) => {
								if (e.shiftKey) pick(f.name, e);
								else pick(f.name, { ctrlKey: true, metaKey: false, shiftKey: false });
							}}
						/>
						<Icon name={f.dir ? 'folder' : 'code'} />
						{#if f.dir}
							<a
								class="name title"
								href={folder(path)}
								draggable="false"
								onclick={(e) => {
									if (!e.ctrlKey && !e.metaKey && !e.shiftKey) return;
									e.preventDefault();
									pick(f.name, e);
								}}
							>
								{f.name}
							</a>
						{:else}
							<button
								class="name"
								onclick={(e) => {
									if (e.ctrlKey || e.metaKey || e.shiftKey) pick(f.name, e);
									else if (opens(f)) open(f);
									else pick(f.name);
								}}
							>
								{f.name}{f.link ? ' (link)' : ''}
							</button>
						{/if}
						<span class="muted size">{f.dir ? '' : size(f.size)}</span>
						<time class="muted modified" datetime={f.modified} title={formatDate(f.modified)}>
							{formatAgo(f.modified)}
						</time>
						<button
							class="quiet"
							aria-haspopup="true"
							aria-label="Actions for {f.name}"
							onclick={(e) => show(e, f)}
						>
							<Icon name="more" />
						</button>
					</li>
				{:else}
					<li class="empty muted">
						This folder is empty.{#if writes}
							Drop files here to upload them.{/if}
					</li>
				{/each}
			</ul>
		</div>
	{/if}
</section>

<!-- Every entry in it is a button or link; choosing one closes it. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<ul
	class="pop menu"
	popover="auto"
	aria-label="Actions"
	bind:this={menu}
	onclick={() => menu!.hidePopover()}
	onkeydown={walk}
	oncontextmenu={(e) => e.preventDefault()}
>
	{#if one}
		{#if one.dir}
			<li><button onclick={() => open(one!)}><Icon name="folder" />Open</button></li>
		{:else if opens(one)}
			<li>
				<button onclick={() => open(one!)}>
					<Icon name={writes ? 'edit' : 'open'} />{writes ? 'Open and edit' : 'Open'}
				</button>
			</li>
		{/if}
		{#if !one.dir && !one.link}
			<li>
				<a class="button" href={content(join(here, one.name))} download={one.name}>
					<Icon name="download" />Download
				</a>
			</li>
		{/if}
	{/if}
	{#if writes}
		{#if chosen.length}
			<li><button onclick={() => hold(true)}><Icon name="cut" />Cut<kbd>Ctrl+X</kbd></button></li>
			<li><button onclick={() => hold(false)}><Icon name="copy" />Copy<kbd>Ctrl+C</kbd></button></li>
		{/if}
		{#if ready}
			<li><button onclick={paste}><Icon name="paste" />Paste<kbd>Ctrl+V</kbd></button></li>
		{/if}
		{#if one}
			<li><button onclick={() => rename(one!)}><Icon name="edit" />Rename<kbd>F2</kbd></button></li>
		{/if}
		{#if chosen.length}
			{#if one && /\.zip$/i.test(one.name) && !one.dir}
				<li>
					<button onclick={() => op({ op: 'unzip', path: join(here, one!.name), to: here })}>
						<Icon name="modpack" />Extract here
					</button>
				</li>
			{:else}
				<li><button onclick={() => zip(chosen)}><Icon name="modpack" />Compress to a zip</button></li>
			{/if}
			<li>
				<button class="danger" onclick={() => (doomed = chosen.map((f) => f.name))}>
					<Icon name="trash" />Delete<kbd>Del</kbd>
				</button>
			</li>
		{:else}
			<li><button onclick={newFile}><Icon name="plus" />New file</button></li>
			<li><button onclick={newFolder}><Icon name="folder" />New folder</button></li>
			<li><button onclick={() => input!.click()}><Icon name="upload" />Upload files</button></li>
		{/if}
	{/if}
	{#if !chosen.length}
		<li><button onclick={all}><Icon name="check" />Select all<kbd>Ctrl+A</kbd></button></li>
		<li><button onclick={() => refreshAll()}><Icon name="history" />Refresh</button></li>
	{/if}
</ul>

<Dialog bind:open={() => !!editing, (v) => v || shut()} title={editing?.path ?? 'File'}>
	{#if editing}
		{const dirty = $derived(editing.text !== editing.was)}
		<form
			class="stack"
			onsubmit={async (e) => {
				e.preventDefault();
				if (await save(editing!)) editing = null;
			}}
		>
			<textarea
				aria-label="Content of the file"
				spellcheck="false"
				autocapitalize="off"
				readonly={!writes}
				bind:value={editing.text}
				onkeydown={(e) => {
					if (!(e.ctrlKey || e.metaKey) || e.key.toLowerCase() !== 's') return;
					e.preventDefault();
					if (writes && dirty) void save(editing!);
				}}></textarea>
			<div class="foot">
				<span class="muted" role="status">
					{editing.text.split('\n').length} lines{writes
						? dirty
							? ', not saved'
							: ', saved'
						: ', to read only'}
				</span>
				<div class="answers">
					<button type="button" onclick={shut}>{writes ? 'Cancel' : 'Close'}</button>
					{#if writes}<button class="primary" disabled={!dirty}>Save</button>{/if}
				</div>
			</div>
		</form>
	{/if}
</Dialog>

<div class="small">
	<Dialog bind:open={() => !!leaving, (v) => !v && (leaving = null)} title="Save your changes?">
		<div class="stack">
			<p>You changed {leaving?.path} and did not save it.</p>
			<div class="answers">
				<button class="danger" onclick={() => (leaving = null)}>Discard</button>
				<button
					onclick={() => {
						editing = leaving;
						leaving = null;
					}}
				>
					Keep editing
				</button>
				<button class="primary" onclick={async () => (await save(leaving!)) && (leaving = null)}>Save</button>
			</div>
		</div>
	</Dialog>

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
							maxlength="200"
							pattern="[^\/\\]+"
							autocomplete="off"
							spellcheck="false"
							{...props}
							bind:value={asking!.value}
							{@attach (field) => {
								// The name without its ending, as that is what mostly changes.
								const dot = field.value.lastIndexOf('.');
								requestAnimationFrame(() => {
									field.focus();
									field.setSelectionRange(0, dot > 0 ? dot : field.value.length);
								});
							}}
						/>{/snippet}
				</Field>
				<div class="answers">
					<button type="button" onclick={() => (asking = null)}>Cancel</button>
					<button class="primary">Save</button>
				</div>
			</form>
		{/if}
	</Dialog>

	<Dialog
		bind:open={() => !!doomed.length, (v) => !v && (doomed = [])}
		title="Delete {doomed.length === 1 ? doomed[0] : `${doomed.length} items`}?"
	>
		<div class="stack">
			<p>{doomed.length === 1 ? 'It is' : 'They are'} removed from the node for good.</p>
			<div class="answers">
				<button onclick={() => (doomed = [])}>Keep {doomed.length === 1 ? 'it' : 'them'}</button>
				<button
					class="destroy"
					onclick={async () =>
						(await op({ op: 'delete', paths: doomed.map((name) => join(here, name)) })) && (doomed = [])}
				>
					Delete
				</button>
			</div>
		</div>
	</Dialog>

	<Dialog bind:open={() => !!replacing.length, (v) => !v && (replacing = [])} title="Replace what is there?">
		<div class="stack">
			<p>
				This folder already has {replacing
					.filter((file) => data.files.some((f) => f.name === file.name))
					.map((file) => file.name)
					.join(', ')}. Uploading replaces it.
			</p>
			<div class="answers">
				<button onclick={() => (replacing = [])}>Cancel</button>
				<button class="primary" onclick={() => upload(replacing)}>Replace</button>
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
		overflow: hidden;
	}
	.drop,
	.over {
		outline: 2px dashed var(--accent);
		outline-offset: -2px;
	}
	nav {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem;
		min-height: 3.5rem;
		padding: 0.35rem 1rem;
		color: var(--ink-2);
	}
	nav .button {
		margin-inline-start: -0.6rem;
	}
	nav a {
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		border-radius: 0.35rem;
	}
	[aria-current] {
		color: var(--ink);
		font-weight: 500;
		text-decoration: none;
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0 0.25rem;
		padding: 0.25rem 0.4rem;
		border-top: 1px solid var(--line);
	}
	.tools button:disabled {
		border-color: transparent;
		background: none;
		opacity: 0.55;
	}
	.tools span {
		margin-inline-start: auto;
		padding-inline: 0.6rem;
		font-size: var(--small);
	}
	.list > ul {
		min-height: 8rem;
		padding: 0;
		list-style: none;
	}
	.line {
		display: grid;
		grid-template-columns: auto auto minmax(0, 1fr) 5rem 8.5rem 2.75rem;
		align-items: center;
		gap: 0.75rem;
		min-height: 3rem;
		padding: 0.1rem 0.5rem 0.1rem 1rem;
		border-top: 1px solid var(--line);
	}
	.line > :first-child {
		width: 1.15rem;
	}
	.line > :nth-child(2) {
		width: 1rem;
		color: var(--ink-2);
	}
	.head {
		min-height: 2.5rem;
		background: var(--ground);
	}
	.head button {
		justify-content: start;
		min-height: 2.25rem;
		padding: 0;
		border: 0;
		background: none;
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 500;
	}
	.head .size,
	.head .modified {
		justify-content: end;
	}
	.flip {
		rotate: 180deg;
	}
	li {
		user-select: none;
	}
	li:hover {
		background: var(--hover);
	}
	.chosen,
	.chosen:hover {
		background: var(--marker);
	}
	.gone {
		opacity: 0.55;
	}
	.empty {
		display: block;
		padding: 1rem;
		border-top: 1px solid var(--line);
	}
	.empty:hover {
		background: none;
	}
	.name {
		/* Beside it, the row is chosen instead of opened. */
		justify-self: start;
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
	li button.name:hover {
		color: var(--link);
	}
	.size,
	.modified {
		font-size: var(--small);
		font-variant-numeric: tabular-nums;
		text-align: end;
	}
	kbd {
		margin-inline-start: auto;
		padding-inline-start: 1.5rem;
		color: var(--ink-2);
		font: inherit;
		font-size: var(--small);
	}
	textarea {
		height: min(68dvh, 44rem);
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
		white-space: pre;
		tab-size: 4;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.small {
		--dialog: 30rem;
	}
	@container (max-width: 44rem) {
		.line {
			grid-template-columns: auto auto minmax(0, 1fr) auto 2.75rem;
		}
		.modified {
			display: none;
		}
	}
</style>
