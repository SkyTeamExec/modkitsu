<script lang="ts">
	import { point, TONES, type Tone } from '#lib/iso.ts';
	type Props = { x?: number; y?: number; z?: number; w?: number; d?: number; h?: number; tone?: Tone };
	let { x = 0, y = 0, z = 0, w = 1, d = 1, h = 1, tone = 'wood' }: Props = $props();
	let [top, left, right] = $derived(TONES[tone]);
	let front = $derived(`M${point(x + w, y + d, z + h)}L${point(x + w, y + d, z)}`);
</script>

<path
	fill={top}
	d="M{point(x, y, z + h)}L{point(x + w, y, z + h)}L{point(x + w, y + d, z + h)}L{point(x, y + d, z + h)}Z"
/>
<path fill={left} d="{front}L{point(x, y + d, z)}L{point(x, y + d, z + h)}Z" />
<path fill={right} d="{front}L{point(x + w, y, z)}L{point(x + w, y, z + h)}Z" />
