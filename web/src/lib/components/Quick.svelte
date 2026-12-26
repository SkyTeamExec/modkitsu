<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	export type Entry = { href: string; label: string; icon: IconName };
</script>

<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { onNavigate } from '$app/navigation';
	import type { components } from '#lib/api/schema.d.ts';
	import { TYPES, type ProjectType } from '#lib/content.ts';
	import { play } from '#lib/motion.ts';
	import Icon from './Icon.svelte';
	// Goes anywhere from the keyboard: pages by name, projects through the search service.
	let { pages }: { pages: Entry[] } = $props();
	let dialog: HTMLDialogElement;
	let input: HTMLInputElement;
	let list: HTMLElement;
	let open = $state(false);
	let typed = $state('');
	let active = $state(0);
	let answer = $state.raw<{ to: string; items: (Entry & { note: string })[] }>({ to: '', items: [] });
	let key = $state('Ctrl');
	let text = $derived(typed.trim());
	let all = $derived(`/search?q=${encodeURIComponent(text)}`);
	let groups = $derived(
		[
			{
				name: 'Pages',
				entries: pages.filter(({ label }) => label.toLowerCase().includes(text.toLowerCase()))
			},
			{ name: 'Projects', entries: text ? answer.items : [] },
			{
				name: 'Everything',
				entries: text
					? [{ href: all, label: `Search all projects for “${text}”`, icon: 'search' as const }]
					: []
			}
		].filter(({ entries }) => entries.length)
	);
	let entries = $derived(groups.flatMap((group) => group.entries));
	const at = (entry: Entry) => entries.indexOf(entry);

	onMount(() => {
		if (/Mac|iPhone|iPad/.test(navigator.platform)) key = '⌘';
	});
	onNavigate(() => dialog.close());

	function show() {
		// Another question is waiting for its answer.
		if (document.querySelector('dialog[open]')) return;
		typed = '';
		active = 0;
		open = true;
		dialog.showModal();
		play(
			dialog,
			{ opacity: [0, 1], transform: ['translateY(-16px) scale(0.97)', 'translateY(0px) scale(1)'] },
			'soft'
		);
	}
	$effect(() => {
		const to = text;
		if (!open || !to) return;
		const stop = new AbortController();
		const timer = setTimeout(async () => {
			type Found = components['schemas']['searchResults']['items'];
			let found: Found = [];
			try {
				const response = await fetch(`/v1/search?limit=6&q=${encodeURIComponent(to)}`, {
					signal: stop.signal
				});
				if (response.ok) found = (await response.json()).items;
			} catch {
				// The last entry still leads to the search page, which says what is wrong.
			}
			if (stop.signal.aborted) return;
			answer = {
				to,
				items: found.map(({ slug, title, type }) => ({
					href: `/projects/${slug}`,
					label: title,
					icon: type as ProjectType,
					note: TYPES[type as ProjectType].one
				}))
			};
		}, 150);
		return () => {
			clearTimeout(timer);
			stop.abort();
		};
	});
	async function keydown(e: KeyboardEvent) {
		const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
		if (by) {
			e.preventDefault();
			active = (active + by + entries.length) % entries.length;
			await tick();
			list.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' });
		} else if (e.key === 'Enter' && !e.isComposing) {
			e.preventDefault();
			// What is listed may still answer the text before this one.
			const old = answer.to !== text && answer.items.some((item) => item === entries[active]);
			const row = old ? '[role="option"][data-all]' : '[aria-selected="true"]';
			list.querySelector<HTMLElement>(row)?.click();
		}
	}
</script>

<svelte:window
	onkeydown={(e) => {
		if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'k') return;
		e.preventDefault();
		if (open) dialog.close();
		else show();
	}}
/>

<a
	class="find"
	href="/search"
	aria-keyshortcuts="Control+K Meta+K"
	onclick={(e) => {
		if (e.ctrlKey || e.metaKey || e.shiftKey) return;
		e.preventDefault();
		show();
	}}
>
	<Icon name="search" /><span>Search projects and pages</span><kbd aria-hidden="true">{key} K</kbd>
</a>

<!-- The browser keeps focus inside, closes on Escape and returns focus afterwards. -->
<dialog bind:this={dialog} aria-label="Quick search" closedby="any" onclose={() => (open = false)}>
	<div class="field">
		<Icon name="search" />
		<!-- svelte-ignore a11y_autofocus -->
		<input
			bind:this={input}
			bind:value={typed}
			autofocus
			type="text"
			maxlength="200"
			autocomplete="off"
			spellcheck="false"
			placeholder="Search projects and pages"
			role="combobox"
			aria-label="Search projects and pages"
			aria-expanded="true"
			aria-autocomplete="list"
			aria-controls="quick"
			aria-activedescendant={entries.length ? `quick-${active}` : undefined}
			oninput={() => (active = 0)}
			onkeydown={keydown}
		/>
		<button type="button" class="quiet" aria-label="Close" onclick={() => dialog.close()}>
			<Icon name="close" />
		</button>
	</div>
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_interactive_supports_focus -->
	<div
		id="quick"
		role="listbox"
		aria-label="Results"
		bind:this={list}
		onclick={(e) => !(e.ctrlKey || e.metaKey || e.shiftKey) && dialog.close()}
	>
		{#each groups as group (group.name)}
			<div role="group" aria-label={group.name}>
				<p aria-hidden="true">{group.name}</p>
				{#each group.entries as entry (entry.href)}
					<a
						role="option"
						id="quick-{at(entry)}"
						href={entry.href}
						tabindex="-1"
						aria-selected={at(entry) === active}
						data-all={entry.href === all || undefined}
						onpointermove={() => (active = at(entry))}
					>
						<Icon name={entry.icon} />
						<span>{entry.label}</span>
						{#if 'note' in entry}<small>{entry.note}</small>{/if}
					</a>
				{/each}
			</div>
		{/each}
	</div>
</dialog>

<style>
	.find {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		width: 100%;
		min-height: 2.75rem;
		padding: 0 0.5rem 0 0.9rem;
		border: 1px solid var(--line);
		border-radius: 0.7rem;
		background: var(--ground);
		color: var(--ink-2);
		text-decoration: none;
		white-space: nowrap;
		cursor: pointer;
	}
	.find:hover {
		border-color: var(--line-strong);
	}
	.find span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	kbd {
		margin-inline-start: auto;
		padding: 0.1rem 0.5rem;
		border: 1px solid var(--line);
		border-radius: 0.4rem;
		background: var(--surface);
		font: inherit;
		font-size: 0.8125rem;
	}
	@media (max-width: 47.99rem) {
		.find {
			justify-content: center;
			width: 2.75rem;
			margin-inline-start: auto;
			padding: 0;
			border-color: transparent;
			background: none;
			color: var(--ink);
		}
		.find kbd {
			display: none;
		}
		/* Still its name. */
		.find span {
			position: absolute;
			width: 1px;
			height: 1px;
			clip-path: inset(50%);
		}
	}
	dialog {
		width: min(40rem, 100vw - 1.5rem);
		max-width: none;
		max-height: min(36rem, 80dvh);
		margin: min(12vh, 6rem) auto auto;
		padding: 0;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--surface);
		box-shadow: var(--shadow);
		color: inherit;
	}
	dialog[open] {
		display: flex;
		flex-direction: column;
	}
	dialog::backdrop {
		background: rgb(8 12 22 / 0.55);
	}
	.field {
		display: flex;
		flex: none;
		align-items: center;
		gap: 0.25rem;
		padding: 0.4rem 0.5rem 0.4rem 1.1rem;
		border-bottom: 1px solid var(--line);
		color: var(--ink-2);
	}
	input {
		border: 0;
		background: none;
		color: var(--ink);
		font-size: 1.0625rem;
	}
	/* The field is all there is to type in, and its caret shows it. */
	input:focus-visible {
		outline: none;
	}
	.field:has(input:focus-visible) {
		box-shadow: inset 0 -2px 0 var(--accent);
	}
	[role='listbox'] {
		padding: 0.5rem;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	p {
		padding: 0.6rem 0.75rem 0.25rem;
		color: var(--ink-2);
		font-size: var(--small);
	}
	[role='option'] {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		min-height: 2.6rem;
		padding: 0.3rem 0.75rem;
		border-radius: 0.6rem;
		color: var(--ink);
		text-decoration: none;
	}
	[role='option'] > :global(svg) {
		color: var(--ink-2);
	}
	[role='option'] span {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	[aria-selected='true'] {
		background: var(--hover);
	}
	small {
		margin-inline-start: auto;
		color: var(--ink-2);
	}
	@media (forced-colors: active) {
		[aria-selected='true'] {
			outline: 2px solid;
			outline-offset: -2px;
		}
	}
</style>
