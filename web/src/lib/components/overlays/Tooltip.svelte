<script lang="ts">
	import { flushSync } from 'svelte';
	import { place } from '#lib/popup.ts';
	// Shows `data-tip` of what is pointed at or focused. It repeats what the element is called, for
	// people who see only its icon; so it is hidden from screen readers.
	let tip: HTMLElement;
	let text = $state('');
	let timer: ReturnType<typeof setTimeout>;

	function show(target: EventTarget | null, delay: number) {
		const on = target instanceof Element ? target.closest<HTMLElement>('[data-tip]') : null;
		hide();
		if (!on) return;
		// Where the name is written out already, it needs no second one.
		const label = on.querySelector<HTMLElement>('.label');
		if (label && getComputedStyle(label).opacity !== '0') return;
		timer = setTimeout(() => {
			if (!on.isConnected) return;
			// Written at once, as it is measured next.
			flushSync(() => (text = on.dataset.tip!));
			tip.showPopover();
			const box = on.getBoundingClientRect();
			const beside = on.closest('#nav') && box.right < innerWidth / 2;
			if (beside) place(tip, { x: box.right + 6, y: box.top + box.height / 2 - 26 });
			else place(tip, on, { middle: true });
		}, delay);
	}
	function hide() {
		clearTimeout(timer);
		if (tip?.matches(':popover-open')) tip.hidePopover();
	}
</script>

<svelte:document
	onpointerover={(e) => e.pointerType === 'mouse' && show(e.target, 350)}
	onfocusin={(e) => (e.target as Element).matches(':focus-visible') && show(e.target, 0)}
	onfocusout={hide}
	onpointerdown={hide}
	onkeydown={(e) => e.key === 'Escape' && hide()}
	onscrollcapture={hide}
/>
<div class="pop" popover="manual" aria-hidden="true" bind:this={tip}>{text}</div>

<style>
	div {
		padding: 0.35rem 0.7rem;
		border: 0;
		border-radius: 0.5rem;
		background: var(--cap), var(--ink);
		color: var(--ground);
		font-size: var(--small);
		pointer-events: none;
	}
</style>
