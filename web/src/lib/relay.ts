/** What starts a relay on its machine. The same command registers it anew with a new code. */
export function setup(site: string, address: string, code: string) {
	const port = address.split(':').at(-1);
	const image = 'ghcr.io/skyteamexec/modkitsu/relay:latest';
	// A deploy tool may start it under a project name of its own, and may replace the folder with a new one:
	// the updater takes the name it was started with, and starting over mounts the new folder.
	// The code is in a file of its own: the updater then sees the same settings and starts
	// nothing again without need. It waits differently long each time, so that not all relays go at once.
	const compose = `mkdir -p modkitsu-relay && cd modkitsu-relay
cat > compose.yaml <<'EOF'
name: modkitsu-relay
services:
  relay:
    image: ${image}
    container_name: modkitsu-relay
    restart: unless-stopped
    command: --url ${site} --state /data/state.json
    environment:
      RELAY_TOKEN: \${RELAY_TOKEN:-}
    ports:
      - "${port}:25560/tcp"
      - "${port}:25560/udp"
    volumes:
      - relay:/data
  updater:
    image: docker:cli
    container_name: modkitsu-relay-updater
    restart: unless-stopped
    init: true
    working_dir: /relay
    environment:
      COMPOSE_PROJECT_NAME: \${COMPOSE_PROJECT_NAME}
    entrypoint: ["/bin/sh", "-c"]
    command:
      - while sleep $$((3600 + $$RANDOM % 3600)); do ls /relay/*compose.y*ml >/dev/null 2>&1 || exit 1; docker compose pull -q relay && docker compose up -d --no-deps relay; done
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - .:/relay:ro
volumes:
  relay:
    name: modkitsu-relay
EOF
(umask 077 && echo 'RELAY_TOKEN=${code}' > .env)
docker compose up -d`;
	const run = [
		`docker run -d --name modkitsu-relay --restart unless-stopped -p ${port}:25560/tcp -p ${port}:25560/udp`,
		`-v modkitsu-relay:/data -e RELAY_TOKEN=${code} ${image} --url ${site} --state /data/state.json`
	].join(' ');
	return { compose, run };
}

/** A relay moves more at once with it. A container cannot set it for its machine. */
export const BUFFERS =
	"printf 'net.core.rmem_max=7500000\\nnet.core.wmem_max=7500000\\n' | sudo tee /etc/sysctl.d/60-modkitsu-relay.conf && sudo sysctl --system";
