<script lang="ts">
	import { untrack } from 'svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Field from '#lib/components/Field.svelte';
	import {
		colourAt,
		colours,
		fill,
		hex,
		mirrored,
		paint,
		PARTS,
		unhex,
		type Colour,
		type Pixels,
		type Texel
	} from './skin.ts';
	import SkinView from './SkinView.svelte';

	type Made = { name: string; slim: boolean; pixels: Pixels };
	type Props = {
		start: Made;
		/** It changes a skin that is kept already. */
		existing: boolean;
		level: 1 | 2;
		busy: boolean;
		problem: string;
		onsave: (made: Made, copy: boolean) => void;
		/** What it looks like now, after each change. */
		ondraft: (made: Made) => void;
		onclose: () => void;
	};
	let { start, existing, level, busy, problem, onsave, ondraft, onclose }: Props = $props();

	const tools = ['Pencil', 'Fill', 'Eraser', 'Picker'] as const;
	const first = untrack(() => start);
	let pixels = $state.raw(first.pixels);
	let name = $state(first.name);
	let slim = $state(first.slim);
	let tool = $state<(typeof tools)[number]>('Pencil');
	let colour = $state('#f2701d');
	let layer = $state<0 | 1>(0);
	let mirror = $state(true);
	let hidden = $state.raw<ReadonlySet<string>>(new Set());
	// Each picture is 16 KB, so a hundred steps are nothing.
	let past = $state.raw<Pixels[]>([]);
	let future = $state.raw<Pixels[]>([]);
	let before: Pixels | null = null;
	let view: SkinView;
	let leaving = $state(false);
	let changed = $derived(pixels !== first.pixels || slim !== first.slim || name !== first.name);
	// Not while a stroke goes on: the list would jump under the pointer.
	let used = $state.raw(colours(first.pixels, 14));

	function onpaint(at: Texel, begins: boolean) {
		if (begins) before = pixels;
		if (tool === 'Picker') {
			const found = colourAt(pixels, at);
			if (found[3]) colour = hex(found);
			return;
		}
		if (tool === 'Fill' && !begins) return;
		// The game shows holes in the inner layer as black.
		const with_: Colour = tool === 'Eraser' ? [0, 0, 0, 0] : unhex(colour);
		if (tool === 'Eraser' && !layer) return;
		const one = tool === 'Fill' ? fill(pixels, at, slim) : [at];
		const both = mirror ? [...one, ...one.flatMap((t) => mirrored(t.x, t.y, slim) ?? [])] : one;
		if (both.some((t) => String(colourAt(pixels, t)) !== String(with_))) pixels = paint(pixels, both, with_);
	}
	function ondone() {
		if (before && before !== pixels) {
			past = [...past.slice(-99), before];
			future = [];
			used = colours(pixels, 14);
		}
		before = null;
		if (tool === 'Picker') tool = 'Pencil';
	}
	function undo() {
		const last = past.at(-1);
		if (!last) return;
		future = [...future, pixels];
		past = past.slice(0, -1);
		pixels = last;
	}
	function redo() {
		const next = future.at(-1);
		if (!next) return;
		past = [...past, pixels];
		future = future.slice(0, -1);
		pixels = next;
	}
	function key(e: KeyboardEvent) {
		if (
			!(e.ctrlKey || e.metaKey) ||
			(e.target as Element).matches('input:not([type=radio], [type=checkbox])')
		)
			return;
		const pressed = e.key.toLowerCase();
		if (pressed === 'y' || (pressed === 'z' && e.shiftKey)) redo();
		else if (pressed === 'z') undo();
		else return;
		e.preventDefault();
	}
	function show(part: string, on: boolean) {
		hidden = new Set(PARTS.filter((p) => (p === part ? !on : hidden.has(p))));
	}
	const made = () => ({ name: name.trim(), slim, pixels });
	$effect(() => ondraft({ name, slim, pixels }));
</script>

<svelte:window onkeydown={key} onbeforeunload={(e) => changed && !busy && e.preventDefault()} />

<form
	class="stack"
	onsubmit={(e) => {
		e.preventDefault();
		onsave(made(), false);
	}}
>
	<header class="row">
		<svelte:element this={`h${level}`}>{existing ? 'Edit your skin' : 'Draw a skin'}</svelte:element>
		<div class="row">
			<button type="button" disabled={busy} onclick={() => (changed ? (leaving = true) : onclose())}>
				Cancel
			</button>
			{#if existing}
				<button type="button" disabled={busy || !name.trim()} onclick={() => onsave(made(), true)}>
					Save as a copy
				</button>
			{/if}
			<button class="primary" disabled={busy}><Icon name="check" />{busy ? 'Saving' : 'Save'}</button>
		</div>
	</header>
	{#if problem}<p class="error" role="alert">{problem}</p>{/if}
	<div class="desk">
		<div class="panel model">
			<SkinView
				bind:this={view}
				{pixels}
				{slim}
				{hidden}
				{layer}
				{onpaint}
				{ondone}
				outer={layer === 1}
				label="Your skin on a player, to paint on"
			/>
			<p class="muted">Paint on the player. Drag beside it to turn it.</p>
			<div class="row under">
				<button type="button" disabled={!past.length} onclick={undo}>Undo</button>
				<button type="button" disabled={!future.length} onclick={redo}>Redo</button>
				<button type="button" onclick={() => view.around()}>Turn round</button>
			</div>
		</div>
		<div class="panel stack tools">
			<fieldset>
				<legend>Tool</legend>
				<div class="picks">
					{#each tools as value (value)}
						<label>
							<input
								type="radio"
								name="tool"
								{value}
								bind:group={tool}
								disabled={value === 'Eraser' && !layer}
							/>{value}
						</label>
					{/each}
				</div>
			</fieldset>
			<fieldset>
				<legend>Colour</legend>
				<div class="colours">
					<input type="color" bind:value={colour} aria-label="Any colour" />
					{#each used as value (value)}
						<button
							type="button"
							class="swatch"
							aria-label="Colour {value}"
							aria-pressed={colour === value}
							onclick={() => (colour = value)}
						>
							<svg viewBox="0 0 1 1" aria-hidden="true"><rect width="1" height="1" fill={value} /></svg>
						</button>
					{/each}
				</div>
			</fieldset>
			<fieldset>
				<legend>Paint on</legend>
				<div class="picks">
					<label>
						<input
							type="radio"
							name="layer"
							checked={!layer}
							onchange={() => {
								layer = 0;
								if (tool === 'Eraser') tool = 'Pencil';
							}}
						/>Skin
					</label>
					<label>
						<input type="radio" name="layer" checked={!!layer} onchange={() => (layer = 1)} />Hat, jacket and
						sleeves
					</label>
				</div>
			</fieldset>
			<label class="line">
				Paint both sides at once<input type="checkbox" role="switch" bind:checked={mirror} />
			</label>
			<fieldset>
				<legend>Shown parts</legend>
				<div class="picks">
					{#each PARTS as part (part)}
						<label>
							<input
								type="checkbox"
								checked={!hidden.has(part)}
								onchange={(e) => show(part, e.currentTarget.checked)}
							/>{part[0]!.toUpperCase() + part.slice(1)}
						</label>
					{/each}
				</div>
			</fieldset>
			<fieldset>
				<legend>Arms</legend>
				<div class="picks">
					<label>
						<input type="radio" name="slim" checked={!slim} onchange={() => (slim = false)} />Wide
					</label>
					<label><input type="radio" name="slim" checked={slim} onchange={() => (slim = true)} />Slim</label>
				</div>
			</fieldset>
			<Field label="Name">
				{#snippet control(own)}<input bind:value={name} maxlength="64" required {...own} />{/snippet}
			</Field>
		</div>
	</div>
</form>

<div class="small">
	<Dialog bind:open={leaving} title="Leave without saving?">
		<div class="stack">
			<p>What you drew since you opened this skin is lost.</p>
			<div class="answers">
				<button type="button" onclick={() => (leaving = false)}>Keep drawing</button>
				<button type="button" class="destroy" onclick={onclose}>Leave</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	.small {
		display: contents;
		--dialog: 28rem;
	}
	header {
		justify-content: space-between;
	}
	.desk {
		display: grid;
		align-items: start;
		gap: 1rem;
	}
	.model {
		--tall: clamp(16rem, 45svh, 40rem);
	}
	@container (min-width: 46rem) {
		.desk {
			grid-template-columns: minmax(0, 1fr) 21rem;
		}
		.model {
			--tall: clamp(18rem, 100svh - 19rem, 40rem);
			position: sticky;
			top: var(--skin-top, 1rem);
		}
	}
	.under {
		justify-content: center;
		margin-top: 0.75rem;
	}
	.tools {
		gap: 1.1rem;
	}
	legend {
		margin-bottom: 0.4rem;
	}
	.colours {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.colours input,
	.swatch {
		width: 2.25rem;
		min-width: 0;
		height: 2.25rem;
		min-height: 0;
		padding: 0.2rem;
		border: 1px solid var(--line-strong);
		border-radius: 0.5rem;
		background: var(--surface);
	}
	.colours input {
		width: 5rem;
		cursor: pointer;
	}
	.swatch[aria-pressed='true'] {
		outline: 2px solid var(--ink);
		outline-offset: 1px;
	}
	.swatch svg {
		width: 100%;
		height: 100%;
		border-radius: 0.3rem;
	}
	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
	}
</style>
