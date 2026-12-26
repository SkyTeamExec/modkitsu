<script lang="ts">
	import { bend, held, type Joint, type Pose } from './poses.ts';
	// The mascot, drawn for ModKitsu: cut from flat faces like the blocks around it, with a scarf.
	// `<g data-joint>` are the parts that move.
	let { pose = 'stand', shut = false }: { pose?: Pose; shut?: boolean } = $props();
	const at = (joint: Joint) => bend(joint, held(pose, joint));
</script>

{#snippet hind(coat: string, haunch: string, sock: string)}
	<path fill={sock} d="M41 78H50V89L55 91V96H40Z" />
	<path fill={coat} d="M38 66H52L51 81 45.5 84 40 81Z" />
	<path fill={haunch} d="M36 54 50 52 57 60 54 71 46 76 37 71Z" />
{/snippet}
{#snippet fore(coat: string, sock: string)}
	<path fill={sock} d="M74 76H83V89L88 91V96H73Z" />
	<path fill={coat} d="M73 58H85L83.5 78 78.5 81 74 78Z" />
{/snippet}

<g data-joint="whole" transform={at('whole')}>
	<g data-joint="tail" transform={at('tail')}>
		<path fill="#f2701d" d="M46 47 41 59 30 58 15 49 5 34 4 18 14 6 26 13 31 27 40 38Z" />
		<path fill="#c9520a" d="M41 59 30 58 15 49 5 34 20 40 34 51Z" />
		<path fill="#ff8f45" d="M26 13 31 27 40 38 46 47 32 36 22 24Z" />
		<path fill="#ffe9d8" d="M4 18 14 6 26 13 28.5 20 20 19 16 27 9 24 4.6 28Z" />
	</g>
	<g data-joint="hindFar" transform={at('hindFar')}>
		<g transform="translate(8 0)">{@render hind('#a34208', '#a34208', 'light-dark(#1f2330, #3b4562)')}</g>
	</g>
	<g data-joint="foreFar" transform={at('foreFar')}>
		<g transform="translate(7 0)">{@render fore('#a34208', 'light-dark(#1f2330, #3b4562)')}</g>
	</g>
	<g data-joint="trunk" transform={at('trunk')}>
		<path fill="#f2701d" d="M34 52 45 44 78 41 91 47 92 62 82 71 46 72 34 65Z" />
		<path fill="#ff8f45" d="M34 52 45 44 78 41 91 47 74 50 46 52Z" />
		<path fill="#c9520a" d="M34 62 48 65 78 64 82 71 46 72 34 65Z" />
		<path fill="#ffe9d8" d="M82 47 91 47 93 61 82 71 77 62Z" />
	</g>
	<g data-joint="hindNear" transform={at('hindNear')}>
		{@render hind('#dd5c10', '#e8651a', 'light-dark(#2c3242, #4d5a7c)')}
	</g>
	<g data-joint="foreNear" transform={at('foreNear')}>
		{@render fore('#e8651a', 'light-dark(#2c3242, #4d5a7c)')}
	</g>
	<g data-joint="scarf" transform={at('scarf')}>
		<path fill="#2f6b7c" d="M75 49 86 53 80 70 74 67 69 69Z" />
		<path fill="#4794a6" d="M71 41 94 40 96 49 87 55 74 53Z" />
		<path fill="#357687" d="M73 48 95.4 46 96 49 87 55 74 53Z" />
	</g>
	<g data-joint="head" transform={at('head')}>
		<path fill="#c9520a" d="M95 15 103-4 109 19Z" />
		<path fill="#2c3242" d="M100.8 1.3 103-4 105 3Z" />
		<path fill="#f2701d" d="M69 23 79 13H101L110 21 115 31 126 35V41L111 47H80L70 40Z" />
		<path fill="#ff8f45" d="M69 23 79 13H101L110 21 98 22 82 25Z" />
		<path fill="#ffe9d8" d="M66 45 70 36 84 38 92 33H112L126 38V41L111 47H80Z" />
		<path fill="#f0cdb4" d="M66 45 80 42 111 43 126 39V41L111 47H80Z" />
		<path fill="#2c3242" d="M119 31.5 127 33.5V38.5L120.5 37Z" />
		<path fill="#f2701d" d="M73 20 72-5 91 13Z" />
		<path fill="#7a3a26" d="M77.5 14.5 76.7 3.5 86 12.8Z" />
		<path fill="#2c3242" d="M72.3 2 72-5 78.5 1.2Z" />
		{#if shut}
			<path fill="none" stroke="#2c3242" stroke-width="2.4" d="M96 28.5 99 30.5 104 29" />
		{:else}
			<g data-eye>
				<path fill="#1b1f2b" d="M97 23H103.5V32H97Z" />
				<path fill="#fff" d="M100.5 24.5H103V27.5H100.5Z" />
			</g>
		{/if}
	</g>
</g>
