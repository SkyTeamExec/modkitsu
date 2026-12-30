# Modpack manifest: `modkitsu.modpack.v1`

A modpack is a ZIP (`.zip` or `.mrpack` file name) with `modkitsu.modpack.json` at its
root. The manifest names files by hash; the ZIP never carries the JARs themselves.

```json
{
  "format": "modkitsu.modpack.v1",
  "name": "Example Pack",
  "version": "1.0.0",
  "game_version": "1.21.4",
  "loader": "fabric",
  "files": [
    {
      "path": "mods/example.jar",
      "sha512": "<128 lowercase hex characters>",
      "size": 123456,
      "side": "both"
    }
  ]
}
```

| Field | Rule |
| --- | --- |
| `path` | Relative, `/` separated, inside `mods/`, `resourcepacks/`, `shaderpacks/`, `datapacks/` or `config/`; no `..`, no leading `/`, no `\`; unique |
| `sha512` | A file published on ModKitsu (`POST /v1/files/lookup` resolves it) |
| `size` | Bytes, matching the file |
| `side` | `client`, `server` or `both` |

Other files in the ZIP (configuration overrides) are allowed; JAR files are not. The
scanner enforces these rules (stage 4).
