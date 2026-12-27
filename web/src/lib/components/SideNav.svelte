<script lang="ts">
	import { page } from '$app/state';
	import { glide } from '#lib/motion.ts';
	import Icon, { type IconName } from './Icon.svelte';
	type Part = {
		href: string;
		label: string;
		icon: IconName;
		/** Pages below this belong to it too. */ under?: string;
	};
	// The parts of an area. In a line that scrolls sideways; with `tall` it stands beside a wide page.
	let { label, parts, tall = false }: { label: string; parts: Part[]; tall?: boolean } = $props();

	const slide = glide();
	const current = ({ href, under }: Part) =>
		page.url.pathname === href ? 'page' : under && page.url.pathname.startsWith(under) ? 'true' : undefined;
	/** On a phone the current entry may be out of sight. */
	const seen = (nav: HTMLElement) => {
		const at = nav.querySelector<HTMLElement>('a[aria-current]');
		if (at) nav.scrollTo({ left: at.offsetLeft - (nav.clientWidth - at.offsetWidth) / 2 });
	};
</script>

<nav class={['panel', { tall }]} aria-label={label} {@attach seen}>
	<ul>
		{#each parts as part (part.href)}
			<li>
				<a href={part.href} aria-current={current(part)} data-sveltekit-reset="false">
					{#if current(part)}<span {@attach slide}></span>{/if}
					<Icon name={part.icon} />{part.label}
				</a>
			</li>
		{/each}
	</ul>
</nav>

<style>
	nav {
		position: relative;
		overflow-x: auto;
		scrollbar-width: none;
		padding: 0.4rem;
		border-radius: 1.1rem;
	}
	ul {
		display: flex;
		gap: 0.25rem;
		padding: 0;
		list-style: none;
	}
	li {
		flex: 1 0 auto;
	}
	a {
		position: relative;
		display: flex;
		align-items: center;
		justify-content: center;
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
	@container (min-width: 50rem) {
		.tall {
			position: sticky;
			top: 5.5rem;
		}
		.tall ul {
			display: grid;
		}
		.tall a {
			justify-content: start;
		}
	}
</style>
