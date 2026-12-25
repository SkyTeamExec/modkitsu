<script lang="ts">
	import { at } from '#lib/iso.ts';
	import FoxHead from '../FoxHead.svelte';
	// Animals for players: cube heads on cube bodies. They stand with their feet around (x, y, z).
	type Props = { kind?: 'fox' | 'rabbit' | 'badger'; x?: number; y?: number; z?: number; tail?: boolean };
	let { kind = 'fox', x = 0, y = 0, z = 0, tail = false }: Props = $props();
	const coats = {
		fox: ['#c9520a', '#a34208'],
		rabbit: ['#557b95', '#406075'],
		badger: ['#668a4f', '#4d6b3b']
	};
</script>

<g transform={at(x, y, z)}>
	<g transform="translate(-16 -40)">
		{#if tail}
			<path fill="#f2701d" d="M27 33 36 28.5 42 31.5V21L37 18.5 33 20.5V26L27 29Z" />
			<path fill="#ffe3d0" d="M42 21 37 18.5 33 20.5V14.5L37 12.5 42 15Z" />
		{/if}
		<path fill={coats[kind][0]} d="M5 25 16 30.5V45.5L5 40Z" />
		<path fill={coats[kind][1]} d="M27 25 16 30.5V45.5L27 40Z" />
		<path fill="#1a1a1a" opacity=".45" d="M5 36.5 16 42V45.5L5 40ZM27 36.5 16 42V45.5L27 40Z" />
		{#if kind === 'fox'}
			<FoxHead />
		{:else if kind === 'rabbit'}
			<path fill="#e9e4dc" d="M5-7 11-4V9H5ZM27-7 21-4V9H27Z" />
			<path fill="#dba9a0" d="M6.8-3 9.4-1.7V8H6.8ZM25.2-3 22.6-1.7V8H25.2Z" />
			<path fill="#f7f4ee" d="M3 9 16 3 29 9V14.5L16 21 3 14.5Z" />
			<path fill="#e9e4dc" d="M3 14.5 16 21V31L3 24.5Z" />
			<path fill="#d3ccc1" d="M29 14.5 16 21V31L29 24.5Z" />
			<path fill="#c77f74" d="M13 19.5 16 21 19 19.5V22.2L16 23.8 13 22.2Z" />
		{:else}
			<path fill="#3a3d40" d="M3 3.5H9V9H3ZM23 3.5H29V9H23Z" />
			<path fill="#f1f1ee" d="M3 9 16 3 29 9V14.5L16 21 3 14.5Z" />
			<path fill="#3a3d40" d="M5 8 10.5 5.5V18.2L5 15.5ZM27 8 21.5 5.5V18.2L27 15.5Z" />
			<path fill="#f1f1ee" d="M3 14.5 16 21V31L3 24.5Z" />
			<path fill="#d0d0ca" d="M29 14.5 16 21V31L29 24.5Z" />
			<path fill="#1a1a1a" d="M12 19 16 21 20 19V23L16 25 12 23Z" />
		{/if}
		<path
			class="eyes"
			fill={kind === 'badger' ? '#ffffff' : '#1a1a1a'}
			d="M7 10.5H10.4V13.9H7ZM21.6 10.5H25V13.9H21.6Z"
		/>
	</g>
</g>
