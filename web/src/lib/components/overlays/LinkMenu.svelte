<script lang="ts">
	import { goto } from '$app/navigation';
	import { unfold } from '#lib/popup.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import Icon from '../Icon.svelte';
	// A menu for links of this site. Text, pictures and fields keep the browser's, which can spell
	// and paste; Shift and the right button always bring that one.
	let menu: HTMLElement;
	let link = $state<HTMLAnchorElement>();

	function open(e: MouseEvent) {
		const on = (e.target as Element).closest<HTMLAnchorElement>('a[href]');
		if (!on || on.origin !== location.origin || (e.shiftKey && e.button === 2)) return;
		if (getSelection()?.toString()) return;
		e.preventDefault();
		link = on;
		menu.showPopover();
		const box = on.getBoundingClientRect();
		// The keyboard's menu key points nowhere.
		const at = e.clientX || e.clientY ? { x: e.clientX, y: e.clientY } : { x: box.left, y: box.bottom };
		unfold(menu, at);
		menu.querySelector('button')?.focus();
	}
	function pick(what: 'here' | 'tab' | 'copy') {
		menu.hidePopover();
		const href = link!.href;
		if (what === 'here') {
			if (link!.hasAttribute('data-sveltekit-reload')) location.assign(href);
			else void goto(href);
		} else if (what === 'tab') window.open(href, '_blank', 'noopener');
		else
			navigator.clipboard.writeText(href).then(
				() => toast('Link copied'),
				() => toast('Your browser blocked copying. Copy the address from the address bar.')
			);
	}
	function step(e: KeyboardEvent) {
		const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
		if (!by) return;
		e.preventDefault();
		const all = [...menu.querySelectorAll('button')];
		const now = all.indexOf(document.activeElement as HTMLButtonElement);
		all[(now + by + all.length) % all.length]!.focus();
	}
</script>

<svelte:document oncontextmenu={open} />
<div
	class="pop menu"
	popover="auto"
	role="menu"
	tabindex="-1"
	aria-label="Link"
	bind:this={menu}
	onkeydown={step}
>
	<button type="button" role="menuitem" onclick={() => pick('here')}><Icon name="right" />Open</button>
	<button type="button" role="menuitem" onclick={() => pick('tab')}>
		<Icon name="open" />Open in a new tab
	</button>
	<button type="button" role="menuitem" onclick={() => pick('copy')}><Icon name="copy" />Copy link</button>
</div>
