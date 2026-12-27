<script lang="ts">
	import type { gsap as Gsap } from 'gsap';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { play } from '#lib/motion.ts';
	import { theme } from '#lib/theme.ts';
	import { startle, think, wake, type Act, type Fox } from './brain.ts';
	import FoxBody from './FoxBody.svelte';
	import { fox as home } from './home.svelte.ts';
	import { bend, held, JOINTS, type Bend, type Joint, type Pose } from './poses.ts';

	// The fox that lives at the bottom edge of the page. brain.ts decides; GSAP moves the joints from
	// one pose to the next, and steps, breath and tail are laid over that on every frame.
	const POSES: Record<Act, Pose> = {
		...{ sit: 'sit', walk: 'stand', trot: 'stand', sniff: 'sniff', scratch: 'tilt', stretch: 'stretch' },
		...{ sleep: 'sleep', spin: 'stand', stalk: 'low', pounce: 'leap', flee: 'low', watch: 'up' },
		...{ happy: 'tilt', jump: 'stand', puzzled: 'tilt' }
	};
	/** Steps a second and how far the legs swing. */
	const GAITS: Partial<Record<Act, [number, number]>> = {
		walk: [1.5, 20],
		trot: [2.7, 30],
		stalk: [1.2, 12],
		flee: [4.2, 44],
		spin: [3, 26]
	};
	let place = $state<HTMLElement>();
	// Work, warnings and codes are no place for it.
	let welcome = $derived(!/^\/(signin|moderation|admin|settings\/security)(\/|$)/.test(page.url.pathname));
	let about = $derived(home.out && welcome);
	let dozing = $state(false);
	let hearts = $state<number[]>([]);
	let pet = () => {};

	onMount(() => home.start());

	function live(gsap: typeof Gsap, root: HTMLElement) {
		const joints = Object.keys(JOINTS) as Joint[];
		const parts = Object.fromEntries(
			joints.map((j) => [j, root.querySelector<SVGGElement>(`[data-joint="${j}"]`)!])
		) as Record<Joint, SVGGElement>;
		const eye = root.querySelector<SVGGElement>('[data-eye]');
		const base = Object.fromEntries(joints.map((j) => [j, held('sit', j)])) as Record<Joint, Bend>;
		const turn = { side: 1 };
		const hop = { y: 0 };

		let fox: Fox = wake(innerWidth - root.offsetWidth * 1.4);
		let shown: Act | undefined;
		let clock = 0;
		let stride = 0;
		let blink = 2;
		let quiet = 0;
		let typing = 0;
		let night = false;
		let ground = 4;
		let look = 0;
		const width = root.offsetWidth;
		let pointer: { x: number; y: number; speed: number; t: number } | null = null;

		const show = (act: Act) => {
			shown = act;
			dozing = act === 'sleep';
			const quick = act === 'flee' || act === 'pounce' || act === 'jump';
			for (const joint of joints)
				gsap.to(base[joint], {
					...held(POSES[act], joint),
					duration: quick ? 0.16 : act === 'sleep' ? 0.9 : 0.4,
					ease: quick ? 'power2.out' : 'back.out(1.4)',
					overwrite: true
				});
			gsap.killTweensOf(hop);
			gsap.set(hop, { y: 0 });
			if (act === 'pounce')
				gsap.to(hop, {
					keyframes: [
						{ y: -46, ease: 'power2.out' },
						{ y: 0, ease: 'power2.in' }
					],
					duration: 0.62
				});
			if (act === 'jump')
				gsap.to(hop, {
					keyframes: [
						{ y: -34, ease: 'power2.out' },
						{ y: 0, ease: 'bounce.out' }
					],
					duration: 0.6,
					repeat: 1
				});
		};

		const frame = (_: number, passed: number) => {
			const dt = Math.min(passed, 100) / 1000;
			clock += dt;
			quiet += dt;
			typing = Math.max(0, typing - dt);
			if (pointer && performance.now() - pointer.t > 120) pointer.speed *= 0.85;
			const middle = fox.x + width / 2;
			// The window and the theme change seldom; asking costs a layout.
			if ((look -= dt) <= 0) {
				look = 0.5;
				ground = innerWidth >= 768 ? document.getElementById('nav')!.offsetWidth + 24 : 4;
				night = theme() === 'dark';
			}
			fox = think(
				fox,
				{
					from: ground,
					to: document.documentElement.clientWidth - width - 4,
					cursor: pointer && {
						x: pointer.x - width / 2,
						near: Math.hypot(pointer.x - middle, pointer.y - (innerHeight - 50)),
						speed: pointer.speed
					},
					quiet,
					typing: typing > 0,
					night
				},
				dt
			);
			if (fox.act !== shown) show(fox.act);
			if (fox.act !== 'spin') {
				const side = fox.facing;
				if (Math.sign(turn.side) !== side && !gsap.isTweening(turn))
					gsap.to(turn, { side, duration: 0.22, ease: 'power1.inOut' });
			} else turn.side = Math.cos(clock * 9) || 1;

			const over: Partial<Record<Joint, Partial<Bend>>> = {};
			const breath = Math.sin(clock * (fox.act === 'sleep' ? 1.6 : 2.6));
			over.trunk = { s: breath * 0.018 };
			over.head = { y: breath * 0.5 };
			over.tail = { r: Math.sin(clock * 1.9) * 5 };
			over.scarf = { r: Math.sin(clock * 2.3) * 3 };
			const gait = GAITS[fox.act];
			if (gait) {
				const [pace, swing] = gait;
				stride += dt * pace * Math.PI * 2;
				const leg = (phase: number) => ({ r: Math.sin(stride + phase) * swing });
				// Diagonal pairs, as foxes trot; a fleeing one gallops.
				const far = fox.act === 'flee' ? 0.5 : Math.PI;
				over.foreNear = leg(0);
				over.hindNear = leg(fox.act === 'flee' ? Math.PI : far);
				over.foreFar = leg(far);
				over.hindFar = leg(fox.act === 'flee' ? Math.PI + 0.5 : 0);
				const bob = Math.abs(Math.sin(stride)) * swing * 0.09;
				over.whole = { y: -bob };
				over.head = { y: Math.sin(stride * 2) * swing * 0.05 };
				over.tail = { r: Math.sin(stride) * swing * 0.35 - (fox.act === 'flee' ? 30 : 0) };
				over.scarf = { r: Math.sin(stride * 2) * 8 + swing * 0.6 };
			} else if (fox.act === 'happy' || fox.act === 'jump') over.tail = { r: Math.sin(clock * 16) * 16 };
			else if (fox.act === 'sniff') over.head = { x: Math.sin(clock * 9) * 1.6, r: Math.sin(clock * 5) * 3 };
			else if (fox.act === 'scratch') over.hindNear = { r: -46 + Math.sin(clock * 34) * 14, y: -6 };
			else if (fox.act === 'sit' && pointer) {
				// It follows the pointer with its eyes, which are in its whole head.
				const way = Math.atan2(pointer.y - (innerHeight - 70), Math.abs(pointer.x - middle) + 60);
				over.head = { r: Math.max(-24, Math.min(10, (way * 180) / Math.PI / 2)), y: breath * 0.5 };
			}
			for (const joint of joints) {
				const { r, x, y, s } = base[joint];
				const more = over[joint] ?? {};
				parts[joint].setAttribute(
					'transform',
					bend(joint, {
						r: r + (more.r ?? 0),
						x: x + (more.x ?? 0),
						y: y + (more.y ?? 0),
						s: s + (more.s ?? 0)
					})
				);
			}
			blink -= dt;
			if (blink < -0.12) blink = 1.5 + Math.random() * 4;
			const closed = blink < 0 || fox.act === 'sleep' || fox.act === 'happy';
			eye?.setAttribute('transform', closed ? 'translate(0 26) scale(1 0.16)' : '');
			root.style.transform = `translate(${fox.x}px, ${hop.y}px) scaleX(${turn.side || 0.05})`;
		};

		const move = (e: PointerEvent) => {
			quiet = 0;
			const t = performance.now();
			if (e.pointerType !== 'mouse') return;
			const gap = pointer ? Math.max(8, t - pointer.t) : 0;
			const speed =
				pointer && gap < 200 ? (Math.hypot(e.clientX - pointer.x, e.clientY - pointer.y) / gap) * 1000 : 0;
			pointer = { x: e.clientX, y: e.clientY, t, speed: pointer ? pointer.speed * 0.6 + speed * 0.4 : 0 };
		};
		const gone = () => (pointer = null);
		const write = (e: Event) => {
			quiet = 0;
			if ((e.target as Element).matches('input[type="search"]')) typing = 1.5;
		};
		pet = () => {
			fox = startle(fox, 'pet');
			hearts = [...hearts.slice(-4), clock];
		};
		const deaf = home.listen((news) => (fox = startle(fox, news)));
		document.addEventListener('pointermove', move, { passive: true });
		document.documentElement.addEventListener('pointerleave', gone);
		document.addEventListener('input', write);
		gsap.ticker.add(frame);
		return () => {
			deaf();
			gsap.ticker.remove(frame);
			gsap.killTweensOf([turn, hop, ...Object.values(base)]);
			document.removeEventListener('pointermove', move);
			document.documentElement.removeEventListener('pointerleave', gone);
			document.removeEventListener('input', write);
			pet = () => {};
		};
	}

	/** It arrives when the page has nothing better to do. */
	function arrive(root: HTMLElement) {
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		let leave: (() => void) | undefined;
		let gone = false;
		const come = () =>
			import('gsap').then(
				({ gsap }) => {
					if (gone) return;
					leave = live(gsap, root);
					play(root.firstElementChild!, { transform: ['translateY(110%)', 'translateY(0%)'] }, 'soft');
				},
				() => {}
			);
		const later =
			'requestIdleCallback' in window ? requestIdleCallback(come, { timeout: 4000 }) : setTimeout(come, 1500);
		return () => {
			gone = true;
			if ('cancelIdleCallback' in window) cancelIdleCallback(later as number);
			else clearTimeout(later);
			leave?.();
		};
	}
</script>

{#if about}
	<div class="fox" bind:this={place} {@attach arrive}>
		<button
			type="button"
			tabindex="-1"
			aria-hidden="true"
			onclick={() => pet()}
			onpointerdown={(e) => e.stopPropagation()}
		>
			<svg viewBox="0 -8 130 106">
				<FoxBody pose="sit" />
			</svg>
			{#if dozing}<span class="doze"><i></i><i></i><i></i></span>{/if}
			{#each hearts as heart (heart)}
				<svg class="heart" viewBox="0 0 14 12">
					<path d="M2 0h3v2h4V0h3v2h2v4h-2v2h-2v2H8v2H6v-2H4V8H2V6H0V2h2Z" />
				</svg>
			{/each}
		</button>
	</div>
{/if}

<style>
	.fox {
		view-transition-name: fox;
		position: fixed;
		z-index: 1;
		bottom: 0;
		left: 0;
		width: 6.5rem;
		/* Where it sits until it moves, and stays when motion is reduced. */
		transform: translateX(calc(100vw - 8.5rem));
		pointer-events: none;
	}
	button {
		position: relative;
		display: block;
		width: 100%;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 0;
		background: none;
		cursor: grab;
		pointer-events: none;
	}
	button :global(path) {
		pointer-events: auto;
	}
	button > svg:first-child {
		display: block;
		width: 100%;
		overflow: visible;
	}
	.heart {
		position: absolute;
		top: 0;
		left: 60%;
		width: 1rem;
		fill: #e5484d;
		opacity: 0;
		animation: rise 1.1s ease-out;
	}
	.doze i {
		position: absolute;
		top: 40%;
		left: 82%;
		width: 0.4rem;
		height: 0.4rem;
		background: var(--ink-2);
		opacity: 0;
		animation: rise 3s ease-out infinite;
	}
	.doze i:nth-child(2) {
		animation-delay: 1s;
	}
	.doze i:nth-child(3) {
		animation-delay: 2s;
	}
	@keyframes rise {
		20% {
			opacity: 1;
		}
		to {
			opacity: 0;
			transform: translate(1rem, -2.6rem) scale(1.3);
		}
	}
	@media (max-width: 47.99rem) {
		/* On top of the dock. */
		.fox {
			bottom: calc(4.45rem + env(safe-area-inset-bottom));
			width: 3.5rem;
		}
		/* Not over what somebody fills in. */
		:global(:root:has(:is(input, textarea):focus)) .fox {
			display: none;
		}
	}
	@media print {
		.fox {
			display: none;
		}
	}
</style>
