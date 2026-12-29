# ModKitsu brand

<img src="merch/preview.png" alt="Shirts, a mug, a bag and stickers with the mascot of ModKitsu">

## Logo

| | On light | On dark | One colour |
| --- | --- | --- | --- |
| **Mark** | [svg](logo/mark.svg) · [png](logo/mark.png) | the same | [dark](logo/mark-dark.svg) · [light](logo/mark-light.svg) |
| **Logo** | [svg](logo/logo.svg) · [png](logo/logo.png) | [svg](logo/logo-on-dark.svg) · [png](logo/logo-on-dark.png) | [svg](logo/logo-one-colour.svg) |
| **Stacked** | [svg](logo/logo-stacked.svg) · [png](logo/logo-stacked.png) | [svg](logo/logo-stacked-on-dark.svg) · [png](logo/logo-stacked-on-dark.png) | |

The mark is a block seen from its corner that is also the head of a fox. Leave a free edge around it
as wide as one of its ears, and do not turn it, stretch it, change its colours or put it in a box of
its own. Below 24 pixels use the [small version](../web/static/favicon.svg).

## Mascot

| | | | |
| :---: | :---: | :---: | :---: |
| <img src="mascot/hello.webp" width="150" alt="Waving"><br>[hello](mascot/hello.webp) | <img src="mascot/lost.webp" width="150" alt="Looking up"><br>[lost](mascot/lost.webp) | <img src="mascot/empty.webp" width="150" alt="Leaning forward"><br>[empty](mascot/empty.webp) | <img src="mascot/carry.webp" width="150" alt="Holding out her hands"><br>[carry](mascot/carry.webp) |
| <img src="mascot/snow.webp" width="150" alt="In winter"><br>[snow](mascot/snow.webp) | <img src="mascot/lunar.webp" width="150" alt="For the Lunar New Year"><br>[lunar](mascot/lunar.webp) | <img src="mascot/spring.webp" width="150" alt="In spring"><br>[spring](mascot/spring.webp) | <img src="mascot/autumn.webp" width="150" alt="In autumn"><br>[autumn](mascot/autumn.webp) |
| <img src="mascot/summer.webp" width="150" alt="In summer"><br>[summer](mascot/summer.webp) | <img src="mascot/halloween.webp" width="150" alt="For Halloween"><br>[halloween](mascot/halloween.webp) | <img src="mascot/newyear.webp" width="150" alt="For the New Year"><br>[newyear](mascot/newyear.webp) | <img src="mascot/ramadan.webp" width="150" alt="For Ramadan"><br>[ramadan](mascot/ramadan.webp) |
| <img src="mascot/earth.webp" width="150" alt="For Earth Day"><br>[earth](mascot/earth.webp) | <img src="mascot/minecraft.webp" width="150" alt="For the birthday of Minecraft"><br>[minecraft](mascot/minecraft.webp) | <img src="mascot/anniversary.webp" width="150" alt="For the birthday of ModKitsu"><br>[anniversary](mascot/anniversary.webp) | |

A fox girl who dresses for the season. She never stands next to a
security warning.

## Colours and type

| Colour | Value | For |
| --- | --- | --- |
| Fox | `#F2701D` | the mark, and the one action that matters |
| Lit | `#FF8F45` | faces towards the light |
| Shade | `#C9520A` | faces away from it |
| Muzzle | `#FFE3CD` | the light half of the face |
| Night | `#13232B` | text, dark grounds |
| Scarf | `#357687` | a second colour, seldom |

Text on orange is dark; white on it is too faint to read. The typeface is
[Host Grotesk](https://github.com/Element-Type/HostGrotesk) (SIL Open Font License); in the logo its
letters are outlines, so no font has to be installed.

## For sharing and printing

- [`web/static/news/`](../web/static/news/): the banner of each post in the news, named after its address. A new post
  needs one: add its scene to `web/dev/brand.ts`
- [`social/`](social/): link card, avatar (`logo/avatar.png`), headers for X and Discord, the README's banner
- [`merch/`](merch/): [stickers](merch/stickers.svg) with a white edge to cut along, and prints for
  [light](merch/shirt-print-for-light.svg) and [dark](merch/shirt-print-for-dark.svg) shirts. Give a
  printer the SVG. The colours are RGB: ask for a proof, as orange loses strength in CMYK.

## Changing them

Everything here and the icons in `web/static` are drawn by one script from the hills of the website and the
pictures in `mascot/`. Those come from 3D models of 40 MB each, which are not in the repository. After a
change:

```sh
cd web
bun run mascot <folder>   # none.glb and one <season>.glb for each season; needs Edge
bun run brand             # needs Google Chrome
```

## What you may do

The name "ModKitsu", the logo and the mascot are **not** covered by the licenses of the code. You may use
them, unchanged, to write about ModKitsu or to link to it. Anything that suggests you are ModKitsu or
speak for it, a fork under the same name, and selling goods with them need written permission.
