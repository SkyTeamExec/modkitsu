# Stage 12: side navigation, themes, own controls and the fox

Asked for by the user after stage 11. Branch `stage-12-fox-and-controls`.

## Decisions

- **Navigation** is a sidebar (a rail on small laptops, a dock and a sheet on phones). From 1024 px
  on it folds to icons at a button at its foot; the choice is a cookie, so the first paint is right.
- **Header** on every page, a panel that floats like the sidebar: quick search, theme, inbox, account menu or sign in. It navigates
  nothing by itself (the user asked for it back on 2026-12-26).
- **Quick search** (Ctrl+K, or Command+K): pages by name, projects through `GET /v1/search`.
- **Links** stay only inside running text and as titles of what they open; everything that acts looks
  like a button. Inbox and account are buttons with an icon or picture.
- **Theme**: light, dark or like the device, in the cookie `theme`, so the first paint is right. The
  change is a circle that opens from the switch (View Transitions).
- **Background**: blocky hills under a sky. By day a sun, by night a moon and stars; the theme switch
  moves them. Tints stay near the page colour, so text keeps its contrast.
- **Page changes** use View Transitions: the sidebar stays, the page crosses over, a project's icon
  travels from the list to its page. Motion drives small interactions with springs, GSAP the story
  pages and the fox.
- **Native controls**: select, suggestions, month, number, file, tooltips, validation messages,
  confirmation, context menu and share get components of ours. Checkbox, radio, range, colour, progress, meter,
  details, scrollbars and the rest are styled for the whole site in `app.css`. Every form still works
  without JavaScript, with the browser's own control. Not possible for a website: the file window of
  the operating system, permission prompts, the print window, password managers and autofill lists.
- **The fox** (`web/src/lib/fox/`): a brain without DOM (needs and senses in, behaviour out; tested)
  and a body that GSAP moves. It walks along the bottom edge, can be petted, chased off and sent home.
  GSAP is fetched when the page is idle. That replaces the stage 9 rule "GSAP on three pages only".
  With reduced motion the fox sits still and GSAP is not fetched.
- **Sign-in**: Google, Microsoft, GitLab (OAuth with PKCE) and Steam (OpenID 2.0) next to GitHub and
  Discord. `GET /v1/auth/providers` tells the page which are set up. Google and Microsoft know people
  by their real name, so we ask them for the account id only; the person picks a name afterwards.
- **Profile pictures** are copies: identity fetches the provider's picture once (known hosts only),
  makes a 256 px JPEG and serves it itself. Visitors' browsers never talk to the provider. People can
  upload or remove theirs. shortcut: kept in PostgreSQL, about 15 KB each; move to the bucket past
  some 100,000 people.
- **Trending** is the downloads of the last seven closed days, kept by catalog from
  `analytics.daily.closed.v1`. Nothing new counts people.
- **Pages**: numbered in search (`page`, `total` in the API); lists with cursors remember the pages
  already seen. New: `/charts`, `/users/[name]`, `/library`, `/help`, `/developers`, `/admin/users`.
- **Search, project and management pages** were rebuilt afterwards: one panel on top with the name, facts,
  actions and tabs; the content in panels below. Cards carry the colours of the project's icon; the cover of a
  project is its first gallery picture. What a project runs on is summed up from its newest 100 versions.
  Statistics are two charts, one scale each, with the table below them.
- **Lists and menus** swing open from the edge at their button, as CSS transitions that can turn round
  half way. The first version (`unfold`) flashed on the second opening: the browser painted the panel
  before the script began. `veil` in `web/src/lib/popup.ts` now hides it before that first frame.
- **Search filters** take any number of values: within one filter any of them, between filters all.
  `compat` holds every pair of version and loader. The limit is 100 values. They stand on the right.
- **Pages of lists**: search loads on while scrolling, everything else has numbered pages. A list the API
  sends whole is cut in the web app (`Parts.svelte`). The team is one form and at most 50 people, so it is not.
- **Linked accounts**: one account of each provider (`/v1/me/accounts`). Linking begins with a POST and the
  CSRF token, and the sealed flow names who began it; the callback needs the same person signed in, with
  two-factor passed. An account of somebody else is never moved, and the last way in cannot be removed.
- **Dashboard, revenue, inbox, settings** were rebuilt. The inbox and balance beside the projects may be
  missing while their service is down.
- **News and changelog** are Markdown files in the web app (`routes/news/posts`, `routes/changelog`).
- **Legal**: seven texts in our own words, all drafts for a lawyer. No page for California: privacy
  gives the same rights to everybody, and nothing is sold. A lawyer has to confirm that.

## Tasks

- [x] A identity: four providers, pictures, profile editing, public profiles, list of people for admins
- [x] B catalog: trending, authors, projects of a person; search: pages and total
- [x] C web: theme, background, sidebar, page transitions
- [x] D web: own controls
- [x] E web: the fox
- [x] F web: home lists, download counts, pagination, new pages, sign-in, settings
- [x] G sample data, tests, compose and chart settings, docs
- [x] H web: new search, project and management pages; lists that unroll
- [x] I search: several values for each filter; pages for every list; lists that swing open
- [x] J identity: link and unlink providers
- [x] K web: new dashboard, revenue, inbox and settings; news, changelog, legal pages
