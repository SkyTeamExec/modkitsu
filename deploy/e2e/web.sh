#!/usr/bin/env bash
# Stages 6 and 7: publishes test projects through the real API, then runs the browser
# tests of web/e2e against the compose stack. Can be run again.
# usage: docker compose -f deploy/compose.yaml up -d --wait --build && deploy/e2e/web.sh [playwright arguments]
# Needs curl, jq, python3, sha512sum and bun; the browser runs in a container.
# SEED_ONLY=1 stops after publishing.
set -euo pipefail
# shellcheck source=deploy/e2e/lib.sh
. "$(dirname "$0")/lib.sh"
root=$(cd "$(dirname "$0")/../.." && pwd)
search=${SEARCH_URL:-http://localhost:8085}

# jar <nonce>: a clean mod file with its own hash.
jar() {
  python3 - "$work/mod.jar" "$1-$run" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w") as z:
    z.writestr("fabric.mod.json", '{"schemaVersion":1,"id":"e2e","version":"1.0.0"}')
    z.writestr("nonce.txt", sys.argv[2])
PY
}
# create <slug> <type> <title> <summary> [body]: sets $project.
create() {
  project=$(api creator POST "$catalog/v1/projects" "$(jq -n --arg slug "$1-$run" --arg type "$2" --arg title "$3" \
    --arg summary "$4" --arg body "${5:-}" '{$slug, $type, $title, $summary, body_md: $body, license: "MIT"}')" | jq -er .id)
}
# image <icon|gallery> <seed>
image() {
  local begin kind=icon
  [ "$1" = icon ] || kind=scene
  python3 "$root/deploy/e2e/pictures.py" "$kind" "$2" "$work/image.png"
  begin=$(api creator POST "$file/v1/projects/$project/uploads" \
    "{\"filename\":\"image.png\",\"size_bytes\":$(wc -c <"$work/image.png"),\"purpose\":\"$1\"}")
  curl -sSf -o /dev/null -X PUT --data-binary "@$work/image.png" -H 'Content-Type:' "$(jq -er .url <<<"$begin")"
  api creator POST "$file/v1/uploads/$(jq -er .id <<<"$begin")/complete" >/dev/null
}
open_project() { api creator PATCH "$catalog/v1/projects/$project" '{"visibility":"public"}' >/dev/null; }
pictures() { api creator GET "$catalog/v1/projects/$1" | jq -e --argjson n "$2" '.icon != "" and (.gallery | length) == $n' >/dev/null; }

signin

step "settle a month long ago for the administrator, who withdraws it in the browser"
"${compose[@]}" exec -T postgres psql -q -v ON_ERROR_STOP=1 -v "who=$(api admin GET "$identity/v1/me" | jq -er .id)" \
  -U modkitsu -d revenue <"$root/deploy/e2e/earned.sql"

step "publish a library and a mod that needs it"
create cavern-lib mod "Cavern Lib" "Shared code for mods that change caves"
image icon cavern-lib
jar cavern-lib
publish_version 2.1.0 "$work/mod.jar"
open_project
library=$project

read -r -d '' body <<'MD' || true
Caves are too friendly. **Deep Dread** makes the dark below Y=0 worth fearing again, without adding a single new block.

## What it does

- Light falls off faster underground, and torches flicker.
- Footsteps, dripping water and *something else* echo from tunnels you have not opened.
- Mobs keep their distance until your light runs out.

## Settings

| Setting | Default | What it changes |
| --- | --- | --- |
| `darkness` | `0.7` | How quickly light fades |
| `echoes` | `true` | Sounds from unexplored tunnels |

<details>
<summary>dread.toml</summary>

```toml
[dread]
darkness = 0.7
echoes = true
```

</details>

> Works on servers. Players without the mod can still join.

<script>window.pwned = true</script><img src="x" onerror="window.pwned = true">
[Source code](https://example.com/deep-dread) ![Screenshot](https://raw.githubusercontent.com/SkyTeamExec/modkitsu/main/brand/social/header-x.png)
MD
create deep-dread mod "Deep Dread" "Underground caverns turn pitch black and terrifying, with eerie noises and lurking monsters" "$body"
dread=$project
image icon deep-dread
for n in 1 2 3; do image gallery "scene$n"; done
jar dread-forge
release='{"loaders":["forge"],"game_versions":["1.20.1"]}' publish_version 0.9.0 "$work/mod.jar"
jar dread-beta
release='{"channel":"beta","game_versions":["1.21.11"]}' publish_version 1.1.0-beta.1 "$work/mod.jar"
jar dread
release=$(jq -n --arg lib "$library" '{game_versions: ["1.21.1", "1.21.4"], loaders: ["fabric", "quilt"],
  changelog_md: "- Torches flicker less in rain\n- Fixed echoes on servers", dependencies: [{project_id: $lib, kind: "required"}]}') \
  publish_version 1.0.0 "$work/mod.jar"
sha=$(sha512sum "$work/mod.jar" | cut -d' ' -f1)
wait_for "the pictures" pictures "deep-dread-$run" 3
open_project

step "publish enough projects for a second page"
while IFS='|' read -r slug type title summary loader games; do
  create "$slug" "$type" "$title" "$summary"
  image icon "$slug"
  jar "$slug"
  release=$(jq -n --arg loader "$loader" --arg games "$games" '{loaders: [$loader], game_versions: ($games | split(" "))}') \
    publish_version 1.0.0 "$work/mod.jar"
  open_project
done <<'LIST'
harvest-helper|mod|Harvest Helper|Replants wheat and carrots for you after picking them|fabric|1.21.4 1.21.1 1.20.1
chest-sorter|mod|Chest Sorter|Tidies your storage boxes with one click|neoforge|1.21.1
lantern-trails|mod|Lantern Trails|Leaves a faint path of light where you have walked|fabric|1.21.11 1.21.10
slow-rivers|mod|Slow Rivers|Boats drift with the current and water sounds change with depth|quilt|1.20.1
copper-post|mod|Copper Post|Send items between villages through copper pipes|forge|1.20.1 1.19.2
quiet-nights|plugin|Quiet Nights|One sleeping player is enough to skip the night on a server|paper|1.21.4
claim-stakes|plugin|Claim Stakes|Protect a base by placing four fence posts around it|spigot|1.21.4 1.20.6
town-ledger|plugin|Town Ledger|Shared bank books for towns, written on real lecterns|paper|1.21.1
door-bells|plugin|Door Bells|Ring before you enter a claimed house|paper|1.20.4
first-winter|modpack|First Winter|A survival pack about one long cold season|fabric|1.20.1
rail-and-ruin|modpack|Rail and Ruin|Rebuild an old railway across a ruined map|neoforge|1.21.1
small-steps|modpack|Small Steps|A light pack for old laptops and new players|fabric|1.21.4
plain-paper|resourcepack|Plain Paper|Flat colours and thin outlines at 16 by 16|fabric|1.21.4 1.21.1
mossy-stone|resourcepack|Mossy Stone|Older, greener stone textures for overgrown builds|fabric|1.21.4
clear-ores|resourcepack|Clear Ores|Ore textures that colour-blind players can tell apart|fabric|1.21.11 1.21.4
three-hearts|datapack|Three Hearts|Everyone starts with three hearts and earns the rest|fabric|1.21.4
fair-trades|datapack|Fair Trades|Villager prices follow what the village lacks|fabric|1.21.1
night-market|datapack|Night Market|A trader camp appears on every full moon|fabric|1.21.4
kite-season|mod|Kite Season|Fly kites that show the direction of the weather|fabric|1.21.4
map-pins|mod|Map Pins|Write short notes on maps and share them|neoforge|1.21.4
LIST

found() { curl -sS "$search/v1/search?q=Map%20Pins&limit=100" | jq -e --arg id "$1" 'any(.items[]; .id == $id)' >/dev/null; }
wait_for "indexing" found "$project"
similar() { curl -sS "$search/v1/projects/$dread/similar" | jq -e '.items | length > 0' >/dev/null; }
wait_for "similar projects" similar

# Never published, so its page is for its team only.
create still-secret mod "Still Secret" "Not published"

{
  echo "SLUG=deep-dread-$run"
  echo "DRAFT_SLUG=still-secret-$run"
  echo "SHA512=$sha"
  echo "ADMIN=admin$run"
  echo "CREATOR=creator$run"
  echo "TOTP_SECRET=$secret"
  # The browser tests give their own people the moderator role with these.
  echo "ADMIN_SESSION=$(awk '$6 == "__Host-session" {print $7}' "$work/admin")"
  echo "ADMIN_CSRF=$(cat "$work/admin.csrf")"
} >"$root/web/e2e/.env.seed"
[ -z "${SEED_ONLY:-}" ] || exit 0

step "browser tests"
(cd "$root/web" && bun install --frozen-lockfile >/dev/null)
playwright=$(jq -r .version "$root/web/node_modules/@playwright/test/package.json")
# A test cannot reach into the containers, so it leaves the hash of a file that is
# to turn out malicious in e2e/.taint-<id>; this blocks it and rescans.
rm -f "$root"/web/e2e/.taint-*
(while sleep 1; do
  for note in "$root"/web/e2e/.taint-*; do
    [ -f "$note" ] && [[ $note != *.tmp ]] || continue
    sha=$(cat "$note")
    rm "$note"
    [[ $sha =~ ^[0-9a-f]{128}$ ]] || continue
    "${compose[@]}" exec -T postgres psql -q -U modkitsu -d scan -c "INSERT INTO hash_verdicts (sha512, verdict)
      VALUES ('$sha', 'malicious') ON CONFLICT (sha512) DO UPDATE SET verdict = 'malicious'"
    "${compose[@]}" exec -T scan /app rescan
  done
done) &
watcher=$!
trap 'kill "$watcher" 2>/dev/null; rm -rf "$work"' EXIT
docker run --rm --network host --ipc host -u "$(id -u):$(id -g)" -e HOME=/tmp -e CI -v "$root/web:/web" -w /web \
  --env-file "$root/web/e2e/.env.seed" "mcr.microsoft.com/playwright:v$playwright-noble" npx playwright test "$@"

echo "PASS: web"
