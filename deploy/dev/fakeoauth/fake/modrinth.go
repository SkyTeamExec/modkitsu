package fake

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

// modrinthRoutes answers like Modrinth's API and file server. Everybody owns a mod and,
// through an organization, a data pack, has a server, and helps with a mod of somebody else.
func modrinthRoutes(mux *http.ServeMux, picture http.HandlerFunc) {
	type object = map[string]any
	jar := func(name string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, _ := z.Create("fabric.mod.json")
		_, _ = w.Write([]byte(`{"schemaVersion":1,"id":"` + name + `"}`))
		_ = z.Close()
		return b.Bytes()
	}
	mux.HandleFunc("GET /v2/user/{id}/projects", func(w http.ResponseWriter, r *http.Request) {
		id, site := r.PathValue("id"), "http://"+r.Host
		project := func(kind, slug string, more object) object {
			p := object{"id": slug + "~" + id, "slug": slug + "_" + id, "title": slug, "description": "Made by " + id, "body": "# " + slug,
				"project_type": kind, "loaders": []string{"fabric"}, "client_side": "required", "server_side": "unsupported",
				"license": object{"id": "MIT"}, "categories": []string{"worldgen"}, "additional_categories": []string{"unheard-of"},
				"team": "own~" + id, "organization": nil, "icon_url": site + "/data/icon_96.webp", "raw_icon_url": site + "/data/icon.png",
				"gallery":   []object{{"url": site + "/data/shot_350.webp", "raw_url": site + "/data/shot.png"}},
				"downloads": 1234, "followers": 56, "updated": "2026-03-01T00:00:00Z"}
			for k, v := range more {
				p[k] = v
			}
			return p
		}
		writeJSON(w, []object{
			project("mod", "Caves", nil),
			project("mod", "pack", object{"loaders": []string{"datapack"}, "organization": "org~" + id, "team": "empty~" + id,
				"license": object{"id": "MIT OR Apache-2.0"}, "client_side": "unsupported", "server_side": "required"}),
			project("minecraft_java_server", "glow", nil),
			project("mod", "helped", object{"team": "other~" + id}),
		})
	})
	// Which slugs are taken: those of everybody's own projects, and one of somebody else.
	mux.HandleFunc("GET /v2/project/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		if user, ok := strings.CutPrefix(r.PathValue("id"), "caves-"); ok && len(user) > 8 {
			writeJSON(w, object{"id": "Caves~" + user})
		} else if r.PathValue("id") == "sodium" {
			writeJSON(w, object{"id": "AANobbMI"})
		} else {
			http.NotFound(w, r)
		}
	})
	member := func(team, user string, owner bool) object {
		return object{"team_id": team, "user": object{"id": user}, "is_owner": owner}
	}
	ids := func(r *http.Request) (list []string) {
		_ = json.Unmarshal([]byte(r.URL.Query().Get("ids")), &list)
		return list
	}
	mux.HandleFunc("GET /v3/teams", func(w http.ResponseWriter, r *http.Request) {
		teams := [][]object{}
		for _, t := range ids(r) {
			kind, user, _ := strings.Cut(t, "~")
			teams = append(teams, []object{member(t, "somebody", kind != "own"), member(t, user, kind == "own")})
		}
		writeJSON(w, teams)
	})
	mux.HandleFunc("GET /v3/organizations", func(w http.ResponseWriter, r *http.Request) {
		list := []object{}
		for _, o := range ids(r) {
			_, user, _ := strings.Cut(o, "~")
			list = append(list, object{"id": o, "members": []object{member("", user, true), member("", "somebody", false)}})
		}
		writeJSON(w, list)
	})
	mux.HandleFunc("GET /v2/project/{id}/version", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		_, user, _ := strings.Cut(id, "~")
		loader := "fabric"
		if strings.HasPrefix(id, "pack") {
			loader = "datapack"
		}
		file := func(name string) object {
			sum := sha512.Sum512(jar(name))
			return object{"hashes": object{"sha512": hex.EncodeToString(sum[:])}, "url": "http://" + r.Host + "/data/" + name,
				"filename": name, "primary": true, "size": len(jar(name))}
		}
		version := func(number, loader, at string, games ...string) object {
			name := strings.ReplaceAll(id+"-"+number+"-"+loader+".jar", " ", "-")
			return object{"version_number": number, "version_type": "release", "loaders": []string{loader}, "game_versions": games,
				"changelog": "About " + number, "date_published": at,
				"files":        []object{file(name), {"filename": name + ".asc", "url": "http://" + r.Host + "/data/x.asc", "size": 1}},
				"dependencies": []object{{"project_id": "Caves~" + user, "dependency_type": "required"}, {"project_id": "unknown", "dependency_type": "optional"}}}
		}
		writeJSON(w, []object{
			version("2.0.0", loader, "2026-03-01T00:00:00Z", "1.21.4", "99.9"),
			version("2.0.0", "quilt", "2026-02-01T00:00:00Z", "1.21.4"),
			version("v1 (first)", loader, "2026-01-01T00:00:00Z", "1.21.1"),
			version("0.1", loader, "2025-01-01T00:00:00Z", "99.9"),
		})
	})
	mux.HandleFunc("GET /data/{name}", func(w http.ResponseWriter, r *http.Request) {
		switch name := r.PathValue("name"); {
		case strings.HasSuffix(name, ".png"), strings.HasSuffix(name, ".webp"):
			picture(w, r)
		case strings.HasSuffix(name, ".jar"):
			_, _ = w.Write(jar(name))
		default:
			http.NotFound(w, r)
		}
	})
}
