-- +goose Up
-- The news, written by administrators. Without published_on a post is a draft.
CREATE TABLE news (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug          text NOT NULL UNIQUE,
  title         text NOT NULL,
  summary       text NOT NULL,
  body          text NOT NULL,
  published_on  date,
  -- Where the picture is found; empty when there is none and the website draws one.
  banner        text NOT NULL DEFAULT '',
  jpeg          bytea,
  created_at    timestamptz NOT NULL DEFAULT now()
);

-- The posts that were files of the website until now.
-- +goose StatementBegin
INSERT INTO news (slug, title, summary, body, published_on, banner) VALUES
('host-it-yourself', $post$Run ModKitsu on your own server$post$, $post$The whole platform is free software, and one file for Docker Compose starts it.$post$, $post$ModKitsu is published under the GNU AGPL 3.0. You can read the [source code](https://github.com/SkyTeamExec/modkitsu), change it, and run it for your own community. If you offer a changed version to others over the network, the license asks you to offer them its source as well.

# Two ways to install it

- **Docker Compose**, on one server, alone or behind Dokploy.
- **Kubernetes**, with the k3s setup and Helm chart in the repository.

The instructions are in the README. To look around first, `bun run dev` in the `web` folder shows the site with sample data and needs no server at all.$post$, '2026-12-26', '/news/host-it-yourself.png'),
('new-look', $post$A new look, and a fox$post$, $post$ModKitsu has a new design, in light and dark, with search as its centre.$post$, $post$The landscape behind the pages is made of blocks, and there is a fox in it. It walks about, notices what you do, and can be sent home with the button at the foot of the sidebar.

# Search

You can now choose as many Minecraft versions, loaders and sides as you like, all at once. Results go on as you scroll, and when you come back from a project you are where you left off.

# Getting around

Press Ctrl and K anywhere to jump to a page or a project. The sidebar folds to make room, and on a phone the most used pages are at the bottom of the screen.

# For everybody

Everything works with the keyboard, without motion if your system asks for that, and the public pages also without JavaScript.$post$, '2026-12-26', '/news/new-look.png'),
('one-account', $post$One account, several ways to sign in$post$, $post$You can now link GitHub, Discord, Google, GitLab, Microsoft and Steam to the same ModKitsu account.$post$, $post$Until now, whoever signed in with a second provider got a second account. That is over: open [Linked accounts](/settings/accounts) in the settings and add the others you use. Whichever you choose next time, you arrive at the same place.

# What to know

- You can link one account of each provider.
- An account that already belongs to somebody on ModKitsu stays with them. If that is an older account of your own, sign in to it and unlink the provider there, or delete that account.
- The last way to sign in cannot be removed, so nobody locks themselves out.
- Linking changes neither your name nor your picture. We keep only the number of your account at the provider.
- Two-factor sign-in stays on, whichever provider you use.$post$, '2026-12-26', '/news/one-account.png'),
('organizations-and-tags', $post$Organizations, categories and disclosures$post$, $post$Groups can now own projects together, and every project can say what it is about and what to know before downloading it.$post$, $post$# Organizations

Create one on [your organizations](/organizations), invite the others and bring in projects that you own. Everybody has the same role in all of its projects, so a team is set up once. Revenue shares stay with the team of each project.

# Categories

On the new Tags page of your project you choose the categories that fit, and feature up to three. People can filter the search by them.

# Content disclosures

The same page has a short list of things that matter before a download, such as contacting a server or paid parts. Tick what applies and add a note if it needs one. It stands on the project page, where moderators see it too.

# What a project needs

The first page of a project names the projects it needs, and the page of a library lists what is built on it.$post$, '2026-12-26', '/news/organizations-and-tags.png');
-- +goose StatementEnd

-- +goose Down
DROP TABLE news;
