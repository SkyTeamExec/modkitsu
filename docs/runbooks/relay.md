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
3. Paste the command that is shown into the terminal of that machine within a week. It writes
   `modkitsu-relay/compose.yaml` and `modkitsu-relay/.env`, and starts both containers with Docker Compose. Its code
   works once. Until then it can be copied again, in the list or on the page of the relay.

The relay shows as online within a minute, and nodes connect to it by themselves. Its keys are in the volume
`modkitsu-relay`: a container that is made again with the same volume needs no new code.

**Make a new code** replaces a code that was lost or is too old. **Move it to another machine**, on the page of the
relay, does the same for one that is connected: once the new machine uses the code, the old one is out.

The log may say that QUIC wanted a larger receive buffer. It works without. To carry more at once, run the command under
**Carry more at once** on the machine; a container cannot set that itself.

Its country is where it connects from, as Cloudflare sees it. If that is wrong, choose the right one on the page of the
relay. The country only places it on the globe: ways are chosen by what is measured.

## Update one

Those set up with Docker Compose update themselves: the container `modkitsu-relay-updater` looks for a new image every
one to two hours and starts the relay again if there is one. For that it has the socket of Docker, which is as much as
root on that machine: use one that does nothing else. To update by hand instead, take the service `updater` out of
`compose.yaml`. A relay from before that service existed gets it by running the command of a new code once.

The updater also works where a deploy tool, such as Dokploy, runs that file: it keeps to the project name the tool gave,
and starts over when a deploy has replaced the folder. A stack set up before that needs the `updater` service of a
fresh command copied over, then one deploy. `deploy/smoke/relay-updater.sh` tests it.

By hand, one relay at a time, in the folder of its `compose.yaml`:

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
there is none. Until its containers are removed too it waits, and says so in its log; with the code of another relay it
can be used again. To remove them, on the machine: `docker rm -f modkitsu-relay-updater modkitsu-relay && docker volume rm modkitsu-relay`.

Do this at once if the machine was broken into. Somebody who holds a relay can read the traffic of servers in offline
mode and send players elsewhere, but cannot give commands to a node.

## When something is wrong

| What you see | Look at |
| --- | --- |
| Waiting for its first start | `docker logs modkitsu-relay`: a code that was used or is older than a week needs a new one, from the page of the relay |
| The log says that the relay was removed | make one at `/admin/fleet/relays` and run its command on the machine |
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
