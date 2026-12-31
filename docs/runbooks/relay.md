# Relays

A relay carries players to game servers that no port was opened for. Players need the ModKitsu Launcher. Nodes connect
to the relay over QUIC (UDP), launchers over TLS (TCP), on one port number. It keeps only its own keys.

Relays also connect to each other over that port. A player enters at the relay that is fastest for them, and is carried
to the node directly or through a second relay, whichever is measured to be faster. When a relay goes away, the player
goes on over another one after a pause of some seconds and stays in the game. That needs at least **two** relays, and a
launcher, an agent and relays of a version that can do it: agents are updated on their machines.

## Add one

Use a machine with a public address, apart from the site: an attack on the relay then does not reach the site.

1. Open one port in its firewall, for TCP **and** UDP. The example uses 25560.
2. At `/admin/fleet/relays`, choose **Add a relay** and give the address that players reach, with the port. If that is
   a name at Cloudflare, its record must be **DNS only**.
3. Paste the command that is shown into the terminal of that machine within an hour. It writes
   `modkitsu-relay/compose.yaml` and starts it with Docker Compose. Its token works once.

The relay shows as online within a minute, and nodes connect to it by themselves. Its keys are in the volume
`modkitsu-relay`: a container that is made again with the same volume needs no new token.

Its country is where it connects from, as Cloudflare sees it. If that is wrong, choose the right one on the page of the
relay. The country only places it on the globe: ways are chosen by what is measured.

## Update one

One relay at a time, in the folder of its `compose.yaml`:

    docker compose pull && docker compose up -d

Players go on over another relay meanwhile. If there is no other, or some of them have an older launcher, switch
**Takes new players** off first and wait until it has no players.

A relay that was started with `docker run`: `docker pull ghcr.io/skyteamexec/modkitsu/relay:latest`,
`docker rm -f modkitsu-relay`, then the same `docker run` as before without `RELAY_TOKEN`.

## Watch one

The page of a relay shows its processor, memory, network, latency to ModKitsu and players over an hour, a day, a week or
30 days; older figures are deleted. It also has the latency to each node and to the other relays.

## Remove one

**Remove the relay** on its page ends its access at once; its players go on over another relay, or are disconnected if
there is none. Then, on the machine: `docker rm -f modkitsu-relay && docker volume rm modkitsu-relay`.

Do this at once if the machine was broken into. Somebody who holds a relay can read the traffic of servers in offline
mode and send players elsewhere, but cannot give commands to a node.

## When something is wrong

| What you see | Look at |
| --- | --- |
| Waiting for its first start | `docker logs modkitsu-relay`: a token that was used or is older than an hour needs a new relay |
| Offline | the container, and whether the machine reaches the site over HTTPS |
| Online, but no server can be reached | UDP is closed: nodes have no other way in |
| Connected to no other relay | UDP to the address of one of the two is closed |
| Players are thrown out when a relay stops | the only relay, or an older launcher or agent |
| Servers are reached, players are not | TCP is closed |
| Players are told that it is full | the limit of the owner's plan, over all relays together |

## Limits

There is no way in for nodes whose network blocks UDP, no limit on bandwidth, and servers do not see the addresses of
players. A player whose node cannot be reached for 30 seconds is out. If the node itself or the player's own connection
is gone for good, no relay helps. At most 512 connections wait for their ticket at a time.
