<script lang="ts">
	import type { ComponentProps, Snippet } from 'svelte';
	import Icon from './Icon.svelte';
	import ProjectIcon from './ProjectIcon.svelte';
	import SideNav from './SideNav.svelte';
	// The pages behind one project or organization: what it is, and beside them the way from one to the next.
	type Props = {
		back: { href: string; label: string };
		icon: ComponentProps<typeof ProjectIcon>;
		title: string;
		label: string;
		parts: ComponentProps<typeof SideNav>['parts'];
		/** Under the title. */
		facts: Snippet;
		actions: Snippet;
		children: Snippet;
	};
	let { back, icon, title, label, parts, facts, actions, children }: Props = $props();
</script>

<div class={['manage', { alone: !parts.length }]}>
	<header>
		<a class="button quiet" href={back.href}><Icon name="left" />{back.label}</a>
		<div class="head">
			<ProjectIcon {...icon} />
			<div class="what">
				<h1>{title}</h1>
				{@render facts()}
			</div>
			<div class="row actions">{@render actions()}</div>
		</div>
	</header>
	{#if parts.length}<SideNav {label} {parts} tall />{/if}
	<div class="work"><div class="stack">{@render children()}</div></div>
</div>

<style>
	.manage {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1.5rem;
	}
	header {
		display: grid;
		gap: 0.75rem;
		overflow-wrap: anywhere;
	}
	header > .button {
		justify-self: start;
		margin-inline-start: -0.7rem;
	}
	.head {
		--size: 4rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: center;
		gap: 1rem;
	}
	.head > :global(.project-icon) {
		view-transition-name: project-icon;
		border-radius: 0.9rem;
	}
	.what {
		display: grid;
		gap: 0.4rem;
	}
	h1 {
		font-size: clamp(1.5rem, 4cqw, 2.25rem);
	}
	.actions {
		grid-column: 1 / -1;
	}
	.actions > :global(.button) {
		flex: 1 0 auto;
	}
	/* What stands in it measures the room beside the navigation, not the whole page. */
	.work {
		container-type: inline-size;
		min-width: 0;
	}
	@container (min-width: 50rem) {
		.manage:not(.alone) {
			grid-template-columns: 12.5rem minmax(0, 1fr);
		}
		header {
			grid-column: 1 / -1;
		}
		.head {
			--size: 5rem;
			grid-template-columns: auto minmax(0, 1fr) auto;
			gap: 1.25rem;
		}
		.actions {
			grid-column: auto;
		}
	}
</style>
