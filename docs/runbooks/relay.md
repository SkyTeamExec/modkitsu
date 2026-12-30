# Relays

A relay carries players to game servers that no port was opened for. Players need the ModKitsu Launcher. Nodes connect
to the relay over QUIC (UDP), launchers over TLS (TCP), on one port number. It keeps only its own keys.

## Add one

Use a machine with a public address, apart from the site: an attack on the relay then does not reach the site.

1. Open one port in its firewall, for TCP **and** UDP. The example uses 25560.
2. At `/admin/fleet/relays`, choose **Add a relay** and give the address that players reach, with the port.
3. Run the command that is shown, on that machine, within an hour. Its token works once.

The relay shows as online within a minute, and nodes connect to it by themselves. Its keys are in the volume
`modkitsu-relay`: a container that is made again with the same volume needs no new token.

## Update one

Switch **Takes new players** off for it, wait until it has no players, then:

    docker pull ghcr.io/skyteamexec/modkitsu/relay:latest
    docker rm -f modkitsu-relay

Run the same `docker run` as before, without `RELAY_TOKEN`, and switch it on again.

## Remove one

**Remove** at `/admin/fleet/relays` ends its access at once; players on it are disconnected and can join again through
another relay. Then, on the machine: `docker rm -f modkitsu-relay && docker volume rm modkitsu-relay`.

Do this at once if the machine was broken into. Somebody who holds a relay can read the traffic of servers in offline
mode and send players elsewhere, but cannot give commands to a node.

## When something is wrong

| What you see | Look at |
| --- | --- |
| Waiting for its first start | `docker logs modkitsu-relay`: a token that was used or is older than an hour needs a new relay |
| Offline | the container, and whether the machine reaches the site over HTTPS |
| Online, but no server can be reached | UDP is closed: nodes have no other way in |
| Servers are reached, players are not | TCP is closed |
| Players are told that it is full | the limit of the owner's plan, over all relays together |

## Limits

There is no way in for nodes whose network blocks UDP, no limit on bandwidth, and servers do not see the addresses of
players. At most 512 connections wait for their ticket at a time.
