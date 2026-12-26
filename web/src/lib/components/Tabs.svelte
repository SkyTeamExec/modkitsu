<script lang="ts">
	import { page } from '$app/state';
	import { glide } from '#lib/motion.ts';
	let {
		label,
		tabs,
		query = ''
	}: { label: string; tabs: [href: string, text: string][]; query?: string } = $props();

	// The line under the current tab comes over from the one that had it.
	const slide = glide();
</script>

<nav aria-label={label}>
	<ul>
		{#each tabs as [href, text] (href)}
			<li>
				<a
					href="{href}{query}"
					aria-current={page.url.pathname === href ? 'page' : undefined}
					data-sveltekit-reset="false"
				>
					{text}{#if page.url.pathname === href}<span {@attach slide}></span>{/if}
				</a>
			</li>
		{/each}
	</ul>
</nav>

<style>
	ul {
		display: flex;
		overflow-x: auto;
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
	a:focus-visible {
		outline-offset: -3px;
	}
	@media (max-width: 30rem) {
		a {
			padding-inline: 0.55rem;
		}
	}
</style>
