<script lang="ts" module>
	import type { Pixels } from './skin.ts';
	export type Public = { id: string; name: string; by: string; slim: boolean; pixels: Pixels };
</script>

<script lang="ts">
	// Skins that people made public at MineSkin, asked through ModKitsu.
	import type { Snippet } from 'svelte';
	import Loading from '#lib/components/Loading.svelte';
	import { read } from './picture.ts';
	import { isSlim } from './skin.ts';

	let { items = $bindable(), cards }: { items: Public[]; cards: Snippet<[Public[]]> } = $props();

	let wanted = $state('');
	let next = $state('');
	let busy = $state(false);
	let problem = $state('');
	/** Only the answer to what is typed now counts. */
	let asked = 0;

	async function load(q: string, after: string) {
		const mine = ++asked;
		busy = true;
		problem = '';
		try {
			const answer = await fetch(`/v1/content/skins?${new URLSearchParams({ q, after })}`);
			if (!answer.ok) throw new Error();
			const page = (await answer.json()) as { items: { name: string; png: string }[]; next: string };
			const more = await Promise.all(
				page.items.map(async ({ name, png }, n) => {
					const pixels = await read(new Blob([Uint8Array.from(atob(png), (c) => c.charCodeAt(0))]));
					return {
						...{ id: `classic public ${after} ${n}`, name: name.slice(0, 64), by: '' },
						slim: isSlim(pixels),
						pixels
					};
				})
			);
			if (mine !== asked) return;
			items = after ? [...items, ...more] : more;
			next = page.next;
		} catch {
			if (mine === asked) problem = 'The public skins did not arrive. Try again soon.';
		}
		if (mine === asked) busy = false;
	}

	$effect(() => {
		const q = wanted.trim();
		const wait = setTimeout(() => void load(q, ''), q ? 400 : 0);
		return () => clearTimeout(wait);
	});
</script>

<input
	type="search"
	aria-label="Search public skins"
	placeholder="Search"
	maxlength="32"
	bind:value={wanted}
/>
<p class="muted">
	Skins that people made public at <a href="https://mineskin.org">MineSkin</a>. Each stays the work of whoever
	made it.
</p>
{@render cards(items)}
{#if problem}
	<p class="error" role="alert">{problem}</p>
{:else if busy}
	<Loading />
{:else if !items.length}
	<p class="muted" role="status">No public skin with that name here.</p>
{/if}
{#if next && !busy}
	<button type="button" onclick={() => load(wanted.trim(), next)}>More</button>
{/if}
