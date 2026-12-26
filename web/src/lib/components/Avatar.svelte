<script lang="ts">
	// Somebody's picture, or the first letter of their name on a colour that stays theirs.
	let { name, src = '', size = 'normal' }: { name: string; src?: string; size?: 'normal' | 'big' } = $props();
	let tone = $derived([...name].reduce((sum, c) => sum + c.codePointAt(0)!, 0) % 5);
</script>

<!-- Decorative: the name always stands beside it. -->
<span class="tone-{tone} {size}" aria-hidden="true">
	{#if src}<img {src} alt="" width="256" height="256" decoding="async" />{:else}{(
			[...name][0] ?? '?'
		).toUpperCase()}{/if}
</span>

<style>
	span {
		display: inline-grid;
		place-items: center;
		flex: none;
		width: var(--face, 2.25rem);
		aspect-ratio: 1;
		overflow: hidden;
		border-radius: 28%;
		color: #13232b;
		font-weight: 600;
	}
	.big {
		width: 7rem;
		font-size: 3rem;
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.tone-0 {
		background: #ffb68a;
	}
	.tone-1 {
		background: #9dd3b6;
	}
	.tone-2 {
		background: #a5c9e4;
	}
	.tone-3 {
		background: #e9cf86;
	}
	.tone-4 {
		background: #d5b7dc;
	}
</style>
