# Third-party licenses

ModKitsu itself is licensed under AGPL-3.0 ([LICENSE](LICENSE)). This file lists what the web app
ships to browsers and to its server: the packages that end up in the output of `bun run build` in
`web/`, at the versions of `web/bun.lock`. Build and test tools are not shipped and not listed. Each
package's full licence text is in its directory under `web/node_modules`.

The launcher carries its own list with the full texts: `launcher/licenses.ts` writes it before each build, and the
launcher shows it in its settings.

## Needs legal review: GSAP

| Package | Version | Licence | Copyright |
| --- | --- | --- | --- |
| gsap (with ScrollTrigger) | 3.15.1 | [Standard "no charge" license](https://gsap.com/standard-license) | 2008-2026, GreenSock; licensed by Webflow |

- GSAP is **not** open source software. Its licence allows free use on websites, also commercial
  ones. Among other things it forbids use in no-code animation tools that compete with Webflow, and
  removing its notices; the licensor can change it and can end it for a breach.
- Such restrictions are not part of the AGPL. Whether AGPL-3.0 code may be distributed together
  with GSAP, and whether that needs an additional permission ("exception") from ModKitsu's copyright
  holders, **must be reviewed by a lawyer before release**. No exception has been written or granted,
  and nothing here is one.
- GSAP is used by the scenes of `/`, `/about` and `/creators` (`web/src/lib/story.ts`) and by the fox
  at the edge of the page (`web/src/lib/fox/Walker.svelte`). Every page is complete without it, so it
  can be removed by deleting those two imports.
- The build keeps GSAP's notices in the scripts it ships (`web/vite.config.ts`).

## Sent to browsers

| Package | Version | Licence | Copyright |
| --- | --- | --- | --- |
| svelte | 5.63.0 | MIT | 2016-2026 Svelte Contributors |
| @sveltejs/kit | 3.7.0 | MIT | 2020 SvelteKit contributors |
| country-flag-icons, the flags | 1.6.22 | MIT | 2020 @catamphetamine |
| devalue | 6.0.4 | MIT | 2018-19 devalue contributors |
| motion (framer-motion, motion-dom 15.0.3, motion-utils 15.0.0) | 15.0.3 | MIT | Motion B.V. |
| Host Grotesk, variable font (@fontsource-variable/host-grotesk) | 6.0.0 | SIL OFL 1.1 | 2023 The Host Grotesk Project Authors |

## Part of the server platform

Built into the `fleet` service and the node agent (`agent/`), which the owner of a node downloads and runs.

| Module | Version | Licence | Copyright |
| --- | --- | --- | --- |
| github.com/coder/websocket | 1.8.17 | ISC | 2025 Coder |

## Part of the web server

| Package | Version | Licence | Copyright |
| --- | --- | --- | --- |
| @sveltejs/adapter-node, @sveltejs/adapter-server | 6.0.8, 0.2.1 | MIT | SvelteKit contributors |
| cookie | 2.0.2 | MIT | 2012-2014 Roman Shtylman and others |
| dayjs | 1.11.23 | MIT | 2018-present iamkun |
| dom-serializer | 3.2.0 | MIT | 2022 The Cheerio contributors |
| domelementtype, domhandler, domutils, entities | 3.0.0, 6.0.1, 4.1.2, 8.1.0 | BSD-2-Clause | Felix Böhm |
| escape-string-regexp | 4.0.0 | MIT | Sindre Sorhus |
| htmlparser2 | 12.0.0 | MIT | 2010, 2011 Chris Winberry |
| is-plain-object | 5.1.0 | MIT | 2014-2017 Jon Schlinkert |
| launder | 1.7.3 | MIT | 2021 Apostrophe Technologies, Inc. |
| marked | 18.4.4 | MIT | 2018+ MarkedJS; 2011-2018 Christopher Jeffrey |
| nanoid | 3.3.20 | MIT | 2017 Andrey Sitnik |
| openapi-fetch | 0.17.0 | MIT | 2023 Drew Powers |
| picocolors | 1.1.1 | ISC | 2021-2024 Oleksii Raspopov, Kostiantyn Denysov, Anton Verinov |
| postcss | 8.5.35 | MIT | 2013 Andrey Sitnik |
| sanitize-html | 2.19.0 | MIT | 2013-2015 P'unk Avenue LLC |
| source-map-js | 1.3.0 | BSD-3-Clause | 2009-2011 Mozilla Foundation and contributors |
| uqr | 0.1.3 | MIT | Project Nayuki and Anthony Fu |

## Data

The outlines and points of countries (`web/src/lib/globe/world.json`) are made from
[Natural Earth](https://www.naturalearthdata.com/about/terms-of-use/) 5.1.2, which is in the public domain.

## Artwork

The logo, the mascot, the icons and all illustrations were drawn for ModKitsu. They, and the name,
are not covered by the code's licence.
