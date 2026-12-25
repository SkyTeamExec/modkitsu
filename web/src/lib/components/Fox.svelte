<script lang="ts">
	// The mascot. Decorative: the text next to it says what happened. Never used on security warnings.
	let { pose }: { pose: 'peek' | 'lost' | 'empty' | 'carry' } = $props();
	const boxes = { peek: '0 0 44 26', lost: '0 0 96 72', empty: '0 24 96 48', carry: '0 5 64 58' };
</script>

{#snippet head()}
	<path fill="#f2701d" d="M3 1.5 11 7.5H21L29 1.5V14.5L16 21 3 14.5Z" />
	<path fill="#c9520a" d="M5 5.2 9 8.2 5 10.2ZM27 5.2 23 8.2 27 10.2Z" />
	<path fill="#ffe3d0" d="M3 14.5 16 21V31L3 24.5Z" />
	<path fill="#f6c6a5" d="M29 14.5 16 21V31L29 24.5Z" />
	<path fill="#1a1a1a" d="M11.5 18.75 16 21 20.5 18.75V23L16 25.3 11.5 23Z" />
{/snippet}
{#snippet eyes()}
	<path fill="#1a1a1a" d="M7 10.5H10.6V14.1H7ZM21.4 10.5H25V14.1H21.4Z" />
{/snippet}
<!-- An open crate, 40 wide, its front corner at (20, 34). -->
{#snippet crate()}
	<path fill="#8a5a34" d="M0 14 20 24V44L0 34Z" />
	<path fill="#6f4527" d="M40 14 20 24V44L40 34Z" />
	<path fill="#a87245" d="M0 14 20 24V28L0 18ZM40 14 20 24V28L40 18Z" />
{/snippet}

<svg viewBox={boxes[pose]} class={pose} aria-hidden="true">
	{#if pose === 'peek'}
		<g transform="translate(6 1)">
			{@render head()}
			{@render eyes()}
		</g>
		<!-- Paws on the edge, which is the bottom of the picture. -->
		<path fill="#c9520a" d="M0 21H8V26H0ZM36 21H44V26H36Z" />
	{:else if pose === 'lost'}
		<!-- It looks out of a crate whose neighbour is missing. -->
		<path fill="#4a2e1a" d="M8 38 28 28 48 38 28 48Z" />
		<g transform="translate(12 10)">
			{@render head()}
			<path fill="#1a1a1a" d="M7 9H10.6V12.6H7ZM21.4 9H25V12.6H21.4Z" />
		</g>
		<g transform="translate(8 24)">{@render crate()}</g>
		<path
			class="missing"
			d="M52 42 70 33 88 42V60L70 69 52 60ZM52 42 70 51 88 42M70 51V69"
			fill="none"
			stroke-width="1.5"
			stroke-dasharray="3 3"
		/>
	{:else if pose === 'empty'}
		<!-- An empty crate, and a fox looking away from it. -->
		<path fill="#4a2e1a" d="M48 38 68 28 88 38 68 48Z" />
		<g transform="translate(48 24)">{@render crate()}</g>
		<path fill="#c9520a" d="M12 52 24 58V70L12 64ZM36 52 24 58V70L36 64Z" />
		<path fill="#f2701d" d="M12 52 24 46 36 52 24 58Z" />
		<g transform="translate(8 26)">
			{@render head()}
			<path fill="#1a1a1a" d="M7 12.4H10.6V14.1H7ZM21.4 12.4H25V14.1H21.4Z" />
		</g>
	{:else}
		<!-- Carrying a crate on its head. -->
		<path fill="#c98f5c" d="M16 14 32 6 48 14 32 22Z" />
		<path fill="#8a5a34" d="M16 14 32 22V38L16 30Z" />
		<path fill="#6f4527" d="M48 14 32 22V38L48 30Z" />
		<path fill="#f2701d" d="M22.5 11 38.5 19V35L41.5 33.5V17.5L25.5 9.5Z" opacity=".9" />
		<g transform="translate(16 31)">
			{@render head()}
			{@render eyes()}
		</g>
	{/if}
</svg>

<style>
	svg {
		display: block;
		width: 10rem;
		max-width: 100%;
	}
	.peek {
		width: 5.5rem;
	}
	.carry {
		width: 5rem;
	}
	.missing {
		stroke: var(--line-strong);
	}
</style>
