Run ModKitsu on your own server

The whole platform is free software, and one file for Docker Compose starts it.

ModKitsu is published under the GNU AGPL 3.0. You can read the [source code](https://github.com/SkyTeamExec/modkitsu), change it, and run it for your own community. If you offer a changed version to others over the network, the license asks you to offer them its source as well.

# Two ways to install it

- **Docker Compose**, on one server, alone or behind Dokploy.
- **Kubernetes**, with the k3s setup and Helm chart in the repository.

The instructions are in the README. To look around first, `bun run dev` in the `web` folder shows the site with sample data and needs no server at all.
