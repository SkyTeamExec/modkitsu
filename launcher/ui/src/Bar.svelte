<script lang="ts">
	import { getCurrentWindow } from '@tauri-apps/api/window';
	import Icon from '#web/lib/components/Icon.svelte';
	// In place of the bar of the system, which knows nothing of our colours. A Mac keeps its own three
	// buttons over it: see `frame` in app/src/main.rs.
	// shortcut: Windows 11 offers no snap layouts over our button; Win+Z and dragging to an edge still do.
	let { fixed = false }: { /** Cannot change its size. */ fixed?: boolean } = $props();
	const mac = navigator.userAgent.includes('Macintosh');
	// Not in a browser, where src/dev.ts pretends the rest.
	const own = '__TAURI_INTERNALS__' in window && !import.meta.env.DEV ? getCurrentWindow() : undefined;
	let large = $state(false);
	$effect(() => {
		if (!own || fixed || mac) return;
		const look = () => void own.isMaximized().then((is) => (large = is));
		look();
		addEventListener('resize', look);
		return () => removeEventListener('resize', look);
	});
</script>

<header class="bar" data-tauri-drag-region>
	{#if !mac}
		<button type="button" aria-label="Minimise" onclick={() => own?.minimize()}>
			<svg viewBox="0 0 10 10" aria-hidden="true"><path d="M0 5.5H10" /></svg>
		</button>
		{#if !fixed}
			<button type="button" aria-label={large ? 'Restore' : 'Maximise'} onclick={() => own?.toggleMaximize()}>
				<svg viewBox="0 0 10 10" aria-hidden="true">
					<path d={large ? 'M.5 2.5H7.5V9.5H.5ZM2.5 2.5V.5H9.5V7.5H7.5' : 'M.5.5H9.5V9.5H.5Z'} />
				</svg>
			</button>
		{/if}
		<button type="button" class="close" aria-label="Close" onclick={() => own?.close()}>
			<Icon name="close" />
		</button>
	{/if}
</header>

<style>
	.bar {
		display: flex;
		justify-content: end;
		height: var(--bar);
		user-select: none;
	}
	button {
		width: 2.9rem;
		min-height: 0;
		height: 100%;
		padding: 0;
		border: 0;
		border-radius: 0;
		background: none;
		color: var(--ink);
	}
	button:hover {
		background: color-mix(in srgb, var(--ink) 12%, transparent);
	}
	button:focus-visible {
		outline-offset: -3px;
	}
	.close:hover {
		background: #c42b1c;
		color: #fff;
	}
	svg {
		width: 10px;
		height: 10px;
		fill: none;
		stroke: currentcolor;
	}
</style>
