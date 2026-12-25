# Stage 9: landing page

Goal: performance budget and reduced motion are met. Spec: docs/design.md "Cerita di landing page", "Aturan animasi", "Pembagian library animasi".

Four-scene story (find, scan, assemble, play) with original fox mascot SVGs; search box and "Explore mods" in the first viewport without
waiting for animation. GSAP + ScrollTrigger loaded only on /, /about and /creators; never on the same element as Motion or Svelte transitions.
No scroll hijacking; readable without JavaScript; prefers-reduced-motion removes pin, parallax and large movement; only transform and opacity.
THIRD_PARTY_LICENSES.md records GSAP's licence and that an AGPL exception needs legal review (do not write one).
Checks: Lighthouse LCP <= 2.5 s, CLS <= 0.1, INP proxy <= 200 ms; axe; test that no other route requests GSAP.
