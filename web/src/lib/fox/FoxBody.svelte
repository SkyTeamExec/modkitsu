<script lang="ts">
	import { page } from '$app/state';
	import type { Season } from '#lib/season.ts';
	import { bend, held, type Joint, type Pose } from './poses.ts';
	// The mascot, drawn for ModKitsu: cut from flat faces like the blocks around it, with a scarf.
	// `<g data-joint>` are the parts that move. It dresses for the season.
	type Props = { pose?: Pose; shut?: boolean; season?: Season };
	let { pose = 'stand', shut = false, season = page.data.season ?? 'none' }: Props = $props();
	/** The scarf: its face, its end, its fold and its stripes. */
	const scarves: Record<Season, [string, string, string, string?]> = {
		none: ['#4794a6', '#2f6b7c', '#357687'],
		snow: ['#d8544b', '#a8332d', '#bd413a', '#fbf6ee'],
		spring: ['#8cc79a', '#569a6c', '#6bae7e', '#fbdce6'],
		summer: ['#3fb0bd', '#23808f', '#2f95a3', '#fff1b8'],
		autumn: ['#d99a2f', '#9c5a1c', '#b87a22', '#8a3318']
	};
	/** The coat: lit, plain, in shade, on the far side, two for the near legs; its boots, near and far. */
	const coats: Record<Season, [string, string, string, string, string, string, string, string]> = {
		none: [
			...(['#ff8f45', '#f2701d', '#c9520a', '#a34208', '#dd5c10', '#e8651a'] as const),
			...(['light-dark(#2c3242, #4d5a7c)', 'light-dark(#1f2330, #3b4562)'] as const)
		],
		// An arctic fox: white in winter, and blue where the light does not reach.
		snow: ['#eaf3f9', '#c9dae7', '#98b1c5', '#7b96ac', '#b3c8d8', '#bfd2e0', '#b5362f', '#8c2722'],
		spring: ['#ffba92', '#f79a6b', '#d97249', '#b85a38', '#e5845a', '#ee8f63', '#4d8a5f', '#396a48'],
		summer: ['#ffc25c', '#f7a128', '#d07c12', '#a8610c', '#e08c1a', '#eb9622', '#1f7483', '#175a66'],
		autumn: ['#e26a34', '#c9481c', '#9a3210', '#7a260b', '#b23d16', '#bd4219', '#6b4630', '#4e3121']
	};
	let [lit, coat, shade, far, leg, thigh, boot, farBoot] = $derived(coats[season]);
	let [face, end, fold, stripe] = $derived(scarves[season]);
	const at = (joint: Joint) => bend(joint, held(pose, joint));
</script>

{#snippet hind(fur: string, haunch: string, sock: string)}
	<path fill={sock} d="M41 78H50V89L55 91V96H40Z" />
	<path fill={fur} d="M38 66H52L51 81 45.5 84 40 81Z" />
	<path fill={haunch} d="M36 54 50 52 57 60 54 71 46 76 37 71Z" />
{/snippet}
{#snippet fore(fur: string, sock: string)}
	<path fill={sock} d="M74 76H83V89L88 91V96H73Z" />
	<path fill={fur} d="M73 58H85L83.5 78 78.5 81 74 78Z" />
{/snippet}

<g data-joint="whole" transform={at('whole')}>
	<g data-joint="tail" transform={at('tail')}>
		<path fill={coat} d="M46 47 41 59 30 58 15 49 5 34 4 18 14 6 26 13 31 27 40 38Z" />
		<path fill={shade} d="M41 59 30 58 15 49 5 34 20 40 34 51Z" />
		<path fill={lit} d="M26 13 31 27 40 38 46 47 32 36 22 24Z" />
		<path fill="#ffe9d8" d="M4 18 14 6 26 13 28.5 20 20 19 16 27 9 24 4.6 28Z" />
	</g>
	<g data-joint="hindFar" transform={at('hindFar')}>
		<g transform="translate(8 0)">{@render hind(far, far, farBoot)}</g>
	</g>
	<g data-joint="foreFar" transform={at('foreFar')}>
		<g transform="translate(7 0)">{@render fore(far, farBoot)}</g>
	</g>
	<g data-joint="trunk" transform={at('trunk')}>
		<path fill={coat} d="M34 52 45 44 78 41 91 47 92 62 82 71 46 72 34 65Z" />
		<path fill={lit} d="M34 52 45 44 78 41 91 47 74 50 46 52Z" />
		<path fill={shade} d="M34 62 48 65 78 64 82 71 46 72 34 65Z" />
		<path fill="#ffe9d8" d="M82 47 91 47 93 61 82 71 77 62Z" />
	</g>
	<g data-joint="hindNear" transform={at('hindNear')}>
		{@render hind(leg, thigh, boot)}
	</g>
	<g data-joint="foreNear" transform={at('foreNear')}>
		{@render fore(thigh, boot)}
	</g>
	<g data-joint="scarf" transform={at('scarf')}>
		<path fill={end} d="M75 49 86 53 80 70 74 67 69 69Z" />
		<path fill={face} d="M71 41 94 40 96 49 87 55 74 53Z" />
		<path fill={fold} d="M73 48 95.4 46 96 49 87 55 74 53Z" />
		{#if stripe}<path
				fill={stripe}
				d="M77 40.8H81L81.5 54H78ZM89 40.2 92.5 40 94 50.5 91 52.5ZM71.5 60.5 82.7 62.8 81.7 66 70.4 63.8Z"
			/>{/if}
	</g>
	<g data-joint="head" transform={at('head')}>
		<path fill={shade} d="M95 15 103-4 109 19Z" />
		<path fill="#2c3242" d="M100.8 1.3 103-4 105 3Z" />
		<path fill={coat} d="M69 23 79 13H101L110 21 115 31 126 35V41L111 47H80L70 40Z" />
		<path fill={lit} d="M69 23 79 13H101L110 21 98 22 82 25Z" />
		<path fill="#ffe9d8" d="M66 45 70 36 84 38 92 33H112L126 38V41L111 47H80Z" />
		<path fill="#f0cdb4" d="M66 45 80 42 111 43 126 39V41L111 47H80Z" />
		<path fill="#2c3242" d="M119 31.5 127 33.5V38.5L120.5 37Z" />
		<path fill={coat} d="M73 20 72-5 91 13Z" />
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
		<g data-wears={season}>
			{#if season === 'snow'}
				<path fill="#a8332d" d="M80 9 84-7 70-3 64 3 60-1 68-11 86-17 97-9 104 9Z" />
				<path fill="#d8544b" d="M80 9 84-7 74-7 68-11 86-17 97-9 104 9Z" />
				<path fill="#fbf6ee" d="M76 7H107V15H76ZM56-3H66V7H56Z" />
				<path fill="#dfe6ea" d="M76 12H107V15H76ZM56 4H66V7H56Z" />
			{:else if season === 'spring'}
				<path fill="#569a6c" d="M74 12H107V16H74Z" />
				{#each [[78, '#f08cb0'], [90, '#ffffff'], [102, '#f08cb0']] as const as [x, petal] (x)}
					<g transform="translate({x} 11)">
						<path fill={petal} d="M-2-7H2V-3H6V1H2V5H-2V1H-6V-3H-2Z" />
						<path fill="#f4c23c" d="M-2-3H2V1H-2Z" />
					</g>
				{/each}
			{:else if season === 'summer'}
				<path fill="#e6c26b" d="M78 11 81-6H102L105 11Z" />
				<path fill="#f3d78d" d="M78 11 81-6H93L91 11Z" />
				<path fill="#d8544b" d="M78.8 6 78 11H105L104.2 6Z" />
				<path fill="#cfa750" d="M64 11H119V15H64Z" />
				<path fill="#1b1f2b" d="M80 23H112V26H108V33H94V27H80Z" />
				<path fill="#6fc6d2" d="M96 25H100V28H96Z" />
			{:else if season === 'autumn'}
				<path fill="#8a3318" d="M79 10 82-5 91-10 101-5 104 10Z" />
				<path fill="#a9431f" d="M79 10 82-5 91-10 92 10Z" />
				<path fill="#d99a2f" d="M76 8H107V15H76Z" />
				<path fill="#b87a22" d="M81 8H84V15H81ZM89 8H92V15H89ZM97 8H100V15H97Z" />
				<path fill="#e8b84a" d="M92-22 95-18 99-19 98-14 102-11 95-8 88-10 86-14 90-14 89-18Z" />
			{/if}
		</g>
	</g>
</g>
