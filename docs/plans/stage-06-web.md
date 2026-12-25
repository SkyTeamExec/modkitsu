# Stage 6: web

Goal: both main flows (search -> download, upload -> publish) pass in Playwright. Spec: docs/design.md "Identitas dan UI/UX", "Alur utama",
"Gambar", "Keamanan"; PROMPT.md "Tahap 6".

web/: SvelteKit + TypeScript on Bun, SSR, no CSS framework. One origin through Envoy: /v1 -> services, everything else -> web.
Design system: neutral background, thin borders, sidebar, dense tables, accent #F2701D with #1A1A1A text, light and dark, visible focus.
Original fox-and-block SVG logo (legible at 16 px and in one colour); must not resemble Cloudflare, Firefox or Modrinth.
Pages: home, search with filters, project (description, versions, gallery, dependencies, similar), sign in and 2FA, settings (profile, 2FA,
API tokens, export, delete), dashboard (projects, create, edit, team and shares, new version with direct upload and scan status), moderation
(queue, item, reports, appeals), 404 and error pages, terms/privacy/content-rules drafts marked for legal review. Not-official-Minecraft disclaimer in the footer.
Scan wording is "No known threats found", never "100% safe".
Markdown rendered and sanitized on the server. Strict CSP with nonces, no inline handlers. Files and images come from separate origins.
imgproxy: signed URLs only, source limited to our bucket, WebP/AVIF; SVG uploads refused.
Motion (JavaScript API) only for small interactions; prefers-reduced-motion respected. Pages work without JavaScript where they only read.
Tests: Playwright for both flows plus report -> decision, axe on every page, keyboard navigation, 375 px and 1440 px screenshots.
Compose gets Envoy, web and imgproxy so one command starts the whole product on http://localhost:8080.
