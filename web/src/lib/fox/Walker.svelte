<script lang="ts">
	import type { gsap as Gsap } from 'gsap';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { play } from '#lib/motion.ts';
	import { theme } from '#lib/theme.ts';
	import { startle, think, wake, type Act, type Fox } from './brain.ts';
	import { PLAYS, type Clip } from './clips.ts';
	import { fox as home } from './home.svelte.ts';
	import { fetched, picture } from './pictures.ts';
	import Strip from './Strip.svelte';

	// The mascot that lives at the bottom edge of the page. brain.ts decides what it does and where it
	// goes; each thing it does is a strip of pictures, and GSAP turns it round and lets it leap.
	// Work, warnings and codes are no place for it.
	let welcome = $derived(!/^\/(signin|moderation|admin|settings\/security)(\/|$)/.test(page.url.pathname));
	let about = $derived(home.out && welcome);
	let dozing = $state(false);
	let season = $derived(page.data.season ?? 'none');
	let [clip, seconds] = $state.raw<[Clip, number]>(PLAYS.sit);
	let hearts = $state<number[]>([]);
	let turning = $state(false);
	let carried = $state(false);
	let grab: (e: PointerEvent) => void = () => {};
	let wait = () => {};

	onMount(() => home.start());
	// Both have to be there the moment they are wanted.
	$effect(() => {
		if (!about) return;
		void fetched(picture('turn', season));
		void fetched(picture('held', season));
	});

	function live(gsap: typeof Gsap, root: HTMLElement) {
		const TURN = 0.3;
		const hop = { y: 0, tall: 1 };
		// The way its picture looks, and for how long it is still turning away from that.
		let side: 1 | -1 = 1;
		let left = 0;

		let fox: Fox = wake(innerWidth - root.offsetWidth * 1.4);
		let shown: Act | undefined;
		let clock = 0;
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
			const plays = PLAYS[act];
			// What it did before goes on until the next picture is here.
			void fetched(picture(plays[0], season)).then(() => {
				if (shown !== act) return;
				if (clip !== plays[0])
					gsap.fromTo(hop, { tall: 0.93 }, { tall: 1, duration: 0.3, ease: 'back.out(3)' });
				[clip, seconds] = plays;
			});
			gsap.killTweensOf(hop);
			gsap.set(hop, { y: 0, tall: 1 });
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
			if (carried) return paint();
			const middle = fox.x + width / 2;
			// The window and the theme change seldom; asking costs a layout.
			if ((look -= dt) <= 0) {
				look = 0.5;
				ground = innerWidth >= 768 ? (document.getElementById('nav')?.offsetWidth ?? 0) + 24 : 4;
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
			if (turning && (left -= dt) <= 0) {
				turning = false;
				side = side === 1 ? -1 : 1;
			}
			if (!turning && fox.facing !== side) {
				turning = true;
				left = TURN;
			}
			paint();
		};
		const paint = () => {
			root.style.transform = `translate(${fox.x}px, ${hop.y}px) scale(${side}, ${hop.tall})`;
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
		const pet = () => {
			fox = startle(fox, 'pet');
			hearts = [...hearts.slice(-4), clock];
		};
		// Under the cursor it stands still, or nobody would get hold of it.
		wait = () => {
			fox = { ...fox, act: 'sit', left: 1.5, target: fox.x, needs: { ...fox.needs, fear: 0 } };
			pointer = null;
		};
		// Pressed and let go it is petted; pressed and moved it comes along, and falls when let go.
		let drop = () => {};
		grab = (start) => {
			if (start.button !== 0) return;
			drop();
			const [dx, dy] = [start.clientX - fox.x, start.clientY - hop.y];
			let lifted = false;
			const along = (e: PointerEvent) => {
				if (!lifted && Math.hypot(e.clientX - start.clientX, e.clientY - start.clientY) < 6) return;
				if (!lifted) gsap.killTweensOf([fox, hop]);
				lifted = carried = true;
				turning = false;
				hop.tall = 1;
				fox.x = gsap.utils.clamp(0, document.documentElement.clientWidth - width, e.clientX - dx);
				hop.y = gsap.utils.clamp(root.offsetHeight - innerHeight, 0, e.clientY - dy);
			};
			const stop = () => {
				removeEventListener('pointermove', along);
				removeEventListener('pointerup', end);
				removeEventListener('pointercancel', end);
				drop = () => {};
			};
			const end = (e: PointerEvent) => {
				stop();
				if (!lifted) return void (e.type === 'pointerup' && pet());
				gsap.to(fox, { x: Math.max(ground, fox.x), duration: 0.35, ease: 'power1.out' });
				gsap.to(hop, {
					y: 0,
					duration: Math.min(0.8, 0.3 - hop.y / 1200),
					ease: 'bounce.out',
					onComplete: () => {
						carried = false;
						quiet = 0;
						shown = undefined;
						fox = startle({ ...fox, target: fox.x }, 'nothing');
					}
				});
			};
			drop = stop;
			addEventListener('pointermove', along);
			addEventListener('pointerup', end);
			addEventListener('pointercancel', end);
		};
		const deaf = home.listen((news) => (fox = startle(fox, news)));
		document.addEventListener('pointermove', move, { passive: true });
		document.documentElement.addEventListener('pointerleave', gone);
		document.addEventListener('input', write);
		gsap.ticker.add(frame);
		return () => {
			deaf();
			gsap.ticker.remove(frame);
			drop();
			gsap.killTweensOf([fox, hop]);
			carried = turning = false;
			document.removeEventListener('pointermove', move);
			document.documentElement.removeEventListener('pointerleave', gone);
			document.removeEventListener('input', write);
			grab = wait = () => {};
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
	<div class={['fox', { carried }]} {@attach arrive}>
		<button
			type="button"
			tabindex="-1"
			aria-hidden="true"
			onpointerdown={(e) => {
				e.stopPropagation();
				grab(e);
			}}
			onpointerenter={() => wait()}
			ondragstart={(e) => e.preventDefault()}
		>
			{#if carried}
				<Strip clip="held" seconds={1} {season} />
			{:else if turning}
				<Strip clip="turn" seconds={0.3} {season} once />
			{:else}
				<Strip {clip} {seconds} {season} />
			{/if}
			<span class="hand"></span>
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
		transform-origin: 50% 100%;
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
	/* Only where it is drawn: what is next to it on the page can still be clicked. */
	.hand {
		position: absolute;
		inset: 8% 28% 2%;
		pointer-events: auto;
		/* A finger lifts it instead of scrolling the page. */
		touch-action: none;
		user-select: none;
	}
	/* Over everything while somebody holds it. */
	.carried {
		z-index: 50;
	}
	.carried .hand {
		cursor: grabbing;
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
		top: 30%;
		left: 74%;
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
