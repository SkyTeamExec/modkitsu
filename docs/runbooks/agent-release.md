# Release the agent of nodes

Agents replace themselves only by a build that was signed with a key that is not on any server of ModKitsu, so whoever breaks into
the site cannot put a program on the nodes. Without that key, agents never update themselves. The page of a node
then shows the command that updates its agent in place, without a token: the node stays the one it was.

## Once: make the key

In this repository:

    go run ./agent/release keygen <file outside the repository>

Put the line it prints (`var PublicKey = …`) in `agent/update/update.go` and commit that. Keep a copy of the file
offline. If it is lost, nodes can only be updated by hand; if it is stolen, make a new one, and have every node
updated by hand. Agents from before the key existed need that once too.

## The key in CI

CI signs the agent before it builds the image of `fleet`, with the secret `MODKITSU_AGENT_KEY` of the repository: the
content of the key file. Set it once, from the computer that has the file:

    gh secret set MODKITSU_AGENT_KEY < <key file>

On PowerShell: `Get-Content <key file> -Raw | gh secret set MODKITSU_AGENT_KEY`.

Whoever can change a workflow on a branch of the repository can use this key, and with it put a program on every node.
Pull requests from forks get no secrets.

## For each version

1. `go run ./tools/versions` raises the version of the agent if what goes into it changed ([versions](versions.md)).
2. Merge, then deploy `fleet`. CI has signed exactly what its image builds, with the Go version that the `Dockerfile`
   uses for the agent: the bytes have to be the same. `fleet` offers the update only if they are; otherwise its log
   says so.

`fleet` asks a node to update when it connects, which it does again after each deployment, unless its owner switched
that off on the page of the node; there is a button for it then. Agents up to version 3 ask by themselves. An agent that does not connect after an update goes back to the one before it. Servers keep
running meanwhile, and so do players: those who come through a relay are carried by `modkitsu-link.service`, which is
not restarted. It moves to a newer version by itself once nobody plays through it. The one exception is the update
from version 3, where the agent still carried them itself. The owner of a machine can switch updates off with `"auto_update": false` in
`/etc/modkitsu/policy.json`.

## Running your own ModKitsu

An agent downloads only from the hosts in its policy. The default has those of modkitsu.com, so nodes of another
installation need this in `/etc/modkitsu/policy.json` before plugins and mods of that site can be installed. The list
replaces the default one, so name all that are needed (`DefaultPolicy` in `agent/host/host.go`), then run
`systemctl restart modkitsu-agent modkitsu-helper`:

    {"download_hosts": ["piston-data.mojang.com", "fill-data.papermc.io", "meta.fabricmc.net", "github.com",
      "release-assets.githubusercontent.com", "objects.githubusercontent.com", "cdn.modrinth.com",
      "files.example.com"]}

Machines whose policy has its own `download_hosts` since before content could be installed need the new hosts too.

## Snapshots in a bucket of your own

A node also copies each snapshot to Amazon S3, Cloudflare R2 or anything that speaks like them, if it has
`/etc/modkitsu/bucket.json`, made by root with `chmod 600`, followed by `systemctl restart modkitsu-helper`:

    {"endpoint": "https://<account>.r2.cloudflarestorage.com", "region": "auto", "bucket": "backups",
      "prefix": "minecraft", "access_key_id": "...", "secret_access_key": "..."}

Give the key no more than writing to that bucket. How long the copies are kept is a lifecycle rule of the bucket:
ModKitsu never deletes there. To put one back, download its `.zip` and `.json` into the server's folder of snapshots
(`/var/lib/modkitsu/snapshots/<server id>/`). One file is sent in one request, so up to 5 GB.
