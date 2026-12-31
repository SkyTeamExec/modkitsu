<script lang="ts">
	import { page } from '$app/state';
	import { glide } from '#lib/motion.ts';
	let {
		label,
		tabs,
		query = ''
	}: { label: string; tabs: [href: string, text: string, count?: number][]; query?: string } = $props();

	// The line under the current tab comes over from the one that had it.
	const slide = glide();
	/** On a phone the current tab may be out of sight. */
	const seen = (line: HTMLElement) => {
		const list = line.closest('ul')!;
		const [tab, all] = [line.parentElement!.getBoundingClientRect(), list.getBoundingClientRect()];
		list.scrollLeft += tab.left - all.left - (all.width - tab.width) / 2;
	};
</script>

<nav aria-label={label}>
	<ul>
		{#each tabs as [href, text, count] (href)}
			<li>
				<a
					href="{href}{query}"
					aria-current={page.url.pathname === href ? 'page' : undefined}
					data-sveltekit-reset="false"
				>
					{text}{#if count}<b>{count > 99 ? '99+' : count}</b>{/if}{#if page.url.pathname === href}<span
							{@attach seen}
							{@attach slide}
						></span>{/if}
				</a>
			</li>
		{/each}
	</ul>
</nav>

<style>
	ul {
		display: flex;
		overflow: auto hidden;
		padding: 0;
		border-bottom: 1px solid var(--line);
		list-style: none;
	}
	a {
		display: block;
		position: relative;
		padding: 0.6rem 0.85rem calc(0.6rem + 3px);
		color: var(--ink-2);
		text-decoration: none;
		white-space: nowrap;
	}
	a:hover {
		color: var(--ink);
	}
	a[aria-current] {
		color: var(--ink);
		font-weight: 500;
	}
	span {
		position: absolute;
		inset: auto 0 0;
		border-bottom: 3px solid var(--accent);
		transform-origin: left;
	}
	b {
		display: inline-block;
		min-width: 1.4rem;
		margin-inline-start: 0.45rem;
		padding: 0 0.4rem;
		border-radius: 99rem;
		background: var(--chosen);
		color: var(--on-chosen);
		font-size: 0.75rem;
		font-weight: 600;
		line-height: 1.4rem;
		text-align: center;
	}
	a:focus-visible {
		outline-offset: -3px;
	}
	@media (max-width: 30rem) {
		a {
			padding-inline: 0.55rem;
		}
	}
</style>
