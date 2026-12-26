<script lang="ts">
	import { tick } from 'svelte';
	import { play } from '#lib/motion.ts';
	import { appear, place } from '#lib/popup.ts';
	import { advice } from '#lib/validity.ts';
	// The browser still decides what is valid; only its bubble is replaced.
	let bubble: HTMLElement;
	let text = $state('');
	let asked = false;
	let about: HTMLElement | undefined;

	async function refuse(e: Event) {
		e.preventDefault();
		// One bubble, for the first of them.
		if (asked) return;
		asked = true;
		setTimeout(() => (asked = false));
		const field = e.target as HTMLInputElement;
		// A list of ours stands in for some fields.
		const shown = document.querySelector<HTMLElement>(`[data-for="${field.id}"]`) ?? field;
		const say = advice(field);
		about = shown;
		shown.focus();
		shown.scrollIntoView({ block: 'nearest' });
		text = '';
		await tick();
		text = say;
		await tick();
		bubble.showPopover();
		appear(bubble, shown);
		play(shown, { transform: ['translateX(-6px)', 'translateX(0px)'] }, 'soft');
	}
	/** Going to the field scrolls the page, so the bubble moves with it instead of closing. */
	function follow() {
		if (about && bubble?.matches(':popover-open')) place(bubble, about);
	}
	function hide() {
		if (bubble?.matches(':popover-open')) bubble.hidePopover();
	}
</script>

<svelte:document oninvalidcapture={refuse} oninput={hide} onfocusout={hide} onscrollcapture={follow} />
<div class="pop" popover="manual" bind:this={bubble}>{text}</div>
<p class="visually-hidden" role="alert">{text}</p>

<style>
	div {
		max-width: 20rem;
		padding: 0.6rem 0.9rem;
		border-color: var(--bad);
		border-inline-start-width: 4px;
		pointer-events: none;
	}
</style>
