<script lang="ts">
	import { page } from '$app/state';
	let {
		label,
		tabs,
		query = ''
	}: { label: string; tabs: [href: string, text: string][]; query?: string } = $props();
</script>

<nav aria-label={label}>
	<ul>
		{#each tabs as [href, text] (href)}
			<li>
				<a
					href="{href}{query}"
					aria-current={page.url.pathname === href ? 'page' : undefined}
					data-sveltekit-noscroll
				>
					{text}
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
		padding: 0.6rem 0.85rem;
		border-bottom: 3px solid transparent;
		color: var(--ink-2);
		text-decoration: none;
		white-space: nowrap;
	}
	a:hover {
		color: var(--ink);
	}
	a[aria-current] {
		border-color: var(--accent);
		color: var(--ink);
		font-weight: 500;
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
