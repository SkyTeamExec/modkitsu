<script lang="ts">
	import { page } from '$app/state';
	import Icon, { type IconName } from '#lib/components/Icon.svelte';
	import { glide } from '#lib/motion.ts';

	let { children } = $props();
	const parts: [href: string, label: string, icon: IconName][] = [
		['/settings', 'Account', 'person'],
		['/settings/accounts', 'Linked accounts', 'link'],
		['/settings/security', 'Security', 'moderation'],
		['/settings/notifications', 'Notifications', 'inbox'],
		['/settings/tokens', 'API tokens', 'code']
	];
	const slide = glide();
	/** On a phone the entries scroll sideways, and the current one may be out of sight. */
	const seen = (nav: HTMLElement) => {
		const at = nav.querySelector<HTMLElement>(`a[href="${page.url.pathname}"]`);
		if (at) nav.scrollTo({ left: at.offsetLeft - (nav.clientWidth - at.offsetWidth) / 2 });
	};
</script>

<div class="page">
	<h1>Settings</h1>
	<nav class="panel" aria-label="Settings" {@attach seen}>
		<ul>
			{#each parts as [href, label, icon] (href)}
				<li>
					<a
						{href}
						aria-current={page.url.pathname === href ? 'page' : undefined}
						data-sveltekit-reset="false"
					>
						{#if page.url.pathname === href}<span {@attach slide}></span>{/if}
						<Icon name={icon} />{label}
					</a>
				</li>
			{/each}
		</ul>
	</nav>
	<div class="stack">{@render children()}</div>
</div>

<style>
	.page {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1.5rem;
	}
	nav {
		position: relative;
		overflow-x: auto;
		padding: 0.4rem;
		border-radius: 1.1rem;
	}
	ul {
		display: flex;
		gap: 0.25rem;
		padding: 0;
		list-style: none;
	}
	a {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.6rem;
		isolation: isolate;
		min-height: 2.75rem;
		padding: 0 0.85rem;
		border-radius: 0.8rem;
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
		z-index: -1;
		inset: 0;
		border-radius: inherit;
		background: var(--hover);
	}
	a:focus-visible {
		outline-offset: -3px;
	}
	@media (forced-colors: active) {
		a[aria-current] {
			text-decoration: underline;
		}
	}
	@container (min-width: 56rem) {
		.page {
			grid-template-columns: 14rem minmax(0, 46rem);
		}
		h1 {
			grid-column: 1 / -1;
		}
		nav {
			position: sticky;
			top: 5.5rem;
		}
		ul {
			display: grid;
		}
	}
</style>
