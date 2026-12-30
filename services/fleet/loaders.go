package main

// Where the server software of each loader, and the Java it needs, come from.

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// Sources are the metadata APIs; tests point them elsewhere.
type Sources struct {
	Mojang, Paper, Fabric, Adoptium                    string
	Purpur, Leaves, Quilt, NeoForge, Forge, ForgeFiles string
}

var upstream = Sources{
	Mojang:   "https://piston-meta.mojang.com",
	Paper:    "https://fill.papermc.io",
	Fabric:   "https://meta.fabricmc.net",
	Adoptium: "https://api.adoptium.net",

	Purpur:     "https://api.purpurmc.org",
	Leaves:     "https://api.leavesmc.org",
	Quilt:      "https://meta.quiltmc.org",
	NeoForge:   "https://maven.neoforged.net",
	Forge:      "https://files.minecraftforge.net",
	ForgeFiles: "https://maven.minecraftforge.net",
}

type loaderInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Takes string `json:"takes"` // plugin, mod or nothing
	About string `json:"about"`
}

var loaderList = []loaderInfo{
	{"paper", "Paper", "plugin", "Fast and stable. The usual choice for plugins."},
	{"purpur", "Purpur", "plugin", "Paper with many more settings for the game."},
	{"folia", "Folia", "plugin", "Paper for very many players at once. Only plugins made for it work."},
	{"leaves", "Leaves", "plugin", "Paper that keeps vanilla machines and farms working."},
	{"fabric", "Fabric", "mod", "Light, and quick to support new versions."},
	{"quilt", "Quilt", "mod", "A fork of Fabric. Most Fabric mods work."},
	{"neoforge", "NeoForge", "mod", "For big mods and modpacks of recent versions."},
	{"forge", "Forge", "mod", "For big mods and modpacks of older versions."},
	{"vanilla", "Vanilla", "", "The server from Mojang, without plugins or mods."},
}

type gameVersion struct {
	ID     string `json:"id"`
	Stable bool   `json:"stable"`
}

// install is what a node is told to fetch for one loader and version.
type install struct {
	Build     string             `json:"build"`
	Jar       nodeproto.Download `json:"jar"`
	JavaMajor int                `json:"java_major"`
	Setup     *nodeproto.Setup   `json:"setup,omitempty"` // Jar is an installer
}

var errUnknownVersion = httpx.Invalid("unknown_version", "this loader has no server for that version")

type catalogue struct {
	from Sources
	http *http.Client
}

func newCatalogue(from Sources) catalogue {
	return catalogue{from, &http.Client{Timeout: 10 * time.Second}}
}

func (c catalogue) get(ctx context.Context, address string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	// PaperMC asks clients to say who they are.
	req.Header.Set("User-Agent", "ModKitsu (https://modkitsu.com)")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return errUnknownVersion
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
}

type mojangVersion struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

func (c catalogue) mojang(ctx context.Context) ([]mojangVersion, error) {
	var m struct {
		Versions []mojangVersion `json:"versions"`
	}
	err := c.get(ctx, c.from.Mojang+"/mc/game/version_manifest_v2.json", &m)
	return m.Versions, err
}

// versions lists what a loader serves, newest first. The order is the source's:
// version numbers are never parsed.
func (c catalogue) versions(ctx context.Context, loader string) ([]gameVersion, error) {
	out := []gameVersion{}
	switch loader {
	case "vanilla":
		all, err := c.mojang(ctx)
		for _, v := range all {
			if v.Type == "release" || v.Type == "snapshot" {
				out = append(out, gameVersion{v.ID, v.Type == "release"})
			}
		}
		return out, err
	case "paper", "folia":
		// The keys are families, such as "1.21", and their order matters.
		var m struct {
			Versions json.RawMessage `json:"versions"`
		}
		if err := c.get(ctx, c.from.Paper+"/v3/projects/"+loader, &m); err != nil {
			return nil, err
		}
		dec := json.NewDecoder(strings.NewReader(string(m.Versions)))
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		for dec.More() {
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			var family []string
			if err := dec.Decode(&family); err != nil {
				return nil, err
			}
			for _, v := range family {
				out = append(out, gameVersion{v, !strings.Contains(v, "-")})
			}
		}
		return out, nil
	case "purpur", "leaves":
		var m struct {
			Versions []string `json:"versions"` // oldest first
		}
		err := c.get(ctx, map[string]string{"purpur": c.from.Purpur + "/v2/purpur", "leaves": c.from.Leaves + "/v2/projects/leaves"}[loader], &m)
		for _, v := range slices.Backward(m.Versions) {
			out = append(out, gameVersion{v, !strings.Contains(v, "-")})
		}
		return out, err
	case "neoforge", "forge":
		builds, err := c.forges(ctx, loader)
		if err != nil {
			return nil, err
		}
		all, err := c.mojang(ctx)
		for _, v := range all {
			if b := builds(v.ID); b != "" && v.Type == "release" {
				out = append(out, gameVersion{v.ID, !strings.Contains(b, "-")})
			}
			if loader == "forge" && v.ID == "1.12.2" {
				break // what is older has no installer that still works by itself
			}
		}
		return out, err
	case "fabric", "quilt":
		var all []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		}
		err := c.get(ctx, map[string]string{"fabric": c.from.Fabric + "/v2", "quilt": c.from.Quilt + "/v3"}[loader]+"/versions/game", &all)
		for _, v := range all {
			out = append(out, gameVersion{v.Version, v.Stable})
		}
		return out, err
	}
	return nil, httpx.ErrNotFound
}

// forges finds the newest build of Forge or NeoForge for a version of the game, "" if
// there is none.
func (c catalogue) forges(ctx context.Context, loader string) (func(game string) string, error) {
	if loader == "forge" {
		var m struct {
			Promos map[string]string `json:"promos"`
		}
		err := c.get(ctx, c.from.Forge+"/net/minecraftforge/forge/promotions_slim.json", &m)
		return func(game string) string { return cmp.Or(m.Promos[game+"-recommended"], m.Promos[game+"-latest"]) }, err
	}
	var m struct {
		Versions []string `json:"versions"` // oldest first
	}
	err := c.get(ctx, c.from.NeoForge+"/api/maven/versions/releases/net/neoforged/neoforge", &m)
	return func(game string) string {
		// 21.4.x is for 1.21.4, 21.0.x for 1.21, 26.1.2.x for 26.1.2 and 26.1.0.x for 26.1.
		prefix, old := strings.CutPrefix(game, "1.")
		if strings.Count(prefix, ".") < map[bool]int{true: 1, false: 2}[old] {
			prefix += ".0"
		}
		beta := ""
		for _, v := range slices.Backward(m.Versions) {
			if !strings.HasPrefix(v, prefix+".") {
				continue
			}
			if !strings.Contains(v, "-") {
				return v
			}
			beta = cmp.Or(beta, v)
		}
		return beta
	}, err
}

// line is a checksum that is published as a file of its own.
func (c catalogue) line(ctx context.Context, address string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, 200))
	if err != nil {
		return "", err
	}
	sum := strings.TrimSpace(string(b))
	if _, err := hex.DecodeString(sum); err != nil || sum == "" || res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: no checksum, %s", req.URL.Host, res.Status)
	}
	return sum, nil
}

// java is the Java the game version needs, as Mojang says it.
func (c catalogue) java(ctx context.Context, version string) (int, nodeproto.Download, error) {
	all, err := c.mojang(ctx)
	if err != nil {
		return 0, nodeproto.Download{}, err
	}
	for _, v := range all {
		if v.ID != version {
			continue
		}
		var meta struct {
			Java struct {
				Major int `json:"majorVersion"`
			} `json:"javaVersion"`
			Downloads struct {
				Server struct {
					URL  string `json:"url"`
					SHA1 string `json:"sha1"`
				} `json:"server"`
			} `json:"downloads"`
		}
		if err := c.get(ctx, v.URL, &meta); err != nil {
			return 0, nodeproto.Download{}, err
		}
		if meta.Java.Major == 0 {
			meta.Java.Major = 8 // versions too old to say
		}
		return meta.Java.Major, nodeproto.Download{URL: meta.Downloads.Server.URL, SHA1: meta.Downloads.Server.SHA1}, nil
	}
	return 0, nodeproto.Download{}, errUnknownVersion
}

func (c catalogue) resolve(ctx context.Context, loader, version string) (out install, err error) {
	var vanilla nodeproto.Download
	// Paper calls a release candidate what Mojang does, so this finds its Java too.
	if out.JavaMajor, vanilla, err = c.java(ctx, version); err != nil {
		return out, err
	}
	switch loader {
	case "vanilla":
		out.Jar = vanilla
	case "paper", "folia":
		var b struct {
			ID        int    `json:"id"`
			Channel   string `json:"channel"`
			Downloads map[string]struct {
				URL       string `json:"url"`
				Checksums struct {
					SHA256 string `json:"sha256"`
				} `json:"checksums"`
			} `json:"downloads"`
		}
		if err := c.get(ctx, c.from.Paper+"/v3/projects/"+loader+"/versions/"+url.PathEscape(version)+"/builds/latest", &b); err != nil {
			return out, err
		}
		d := b.Downloads["server:default"]
		out.Build = fmt.Sprintf("%d %s", b.ID, strings.ToLower(b.Channel))
		out.Jar = nodeproto.Download{URL: d.URL, SHA256: d.Checksums.SHA256}
	case "purpur":
		var b struct {
			Build string `json:"build"`
		}
		at := c.from.Purpur + "/v2/purpur/" + url.PathEscape(version) + "/"
		if err := c.get(ctx, at+"latest", &b); err != nil {
			return out, err
		}
		// Purpur publishes only an MD5, which proves nothing.
		out.Build, out.Jar.URL = b.Build, at+url.PathEscape(b.Build)+"/download"
	case "leaves":
		var b struct {
			Builds []struct {
				Build     int    `json:"build"`
				Channel   string `json:"channel"`
				Downloads struct {
					Application struct {
						SHA256 string `json:"sha256"`
					} `json:"application"`
				} `json:"downloads"`
			} `json:"builds"` // oldest first
		}
		at := c.from.Leaves + "/v2/projects/leaves/versions/" + url.PathEscape(version) + "/builds"
		if err := c.get(ctx, at, &b); err != nil {
			return out, err
		}
		if len(b.Builds) == 0 {
			return out, errUnknownVersion
		}
		last := b.Builds[len(b.Builds)-1]
		out.Build = strings.TrimSpace(fmt.Sprint(last.Build, " ", last.Channel))
		out.Jar = nodeproto.Download{URL: fmt.Sprintf("%s/%d/downloads/application", at, last.Build), SHA256: last.Downloads.Application.SHA256}
	case "quilt":
		var loaders []struct {
			Version string `json:"version"`
		}
		var installers []struct {
			URL    string `json:"url"`
			Hashes struct {
				SHA256 string `json:"sha256"`
			} `json:"hashes"`
		}
		if err := c.get(ctx, c.from.Quilt+"/v3/versions/loader", &loaders); err != nil {
			return out, err
		}
		if err := c.get(ctx, c.from.Quilt+"/v3/versions/installer", &installers); err != nil {
			return out, err
		}
		for _, l := range loaders {
			if !strings.Contains(l.Version, "-") {
				out.Build = l.Version
				break
			}
		}
		if out.Build == "" || len(installers) == 0 {
			return out, errors.New("quilt lists no loader or installer")
		}
		out.Jar = nodeproto.Download{URL: installers[0].URL, SHA256: installers[0].Hashes.SHA256}
	case "neoforge", "forge":
		builds, err := c.forges(ctx, loader)
		if err != nil {
			return out, err
		}
		if out.Build = builds(version); out.Build == "" {
			return out, errUnknownVersion
		}
		if loader == "neoforge" {
			out.Jar.URL = c.from.NeoForge + "/releases/net/neoforged/neoforge/" + out.Build + "/neoforge-" + out.Build + "-installer.jar"
			out.Jar.SHA256, err = c.line(ctx, out.Jar.URL+".sha256")
		} else {
			full := version + "-" + out.Build
			out.Jar.URL = c.from.ForgeFiles + "/net/minecraftforge/forge/" + full + "/forge-" + full + "-installer.jar"
			out.Jar.SHA1, err = c.line(ctx, out.Jar.URL+".sha1")
		}
		if err != nil {
			return out, err
		}
	case "fabric":
		latest := func(kind string) (string, error) {
			var all []struct {
				Version string `json:"version"`
				Stable  bool   `json:"stable"`
			}
			if err := c.get(ctx, c.from.Fabric+"/v2/versions/"+kind, &all); err != nil {
				return "", err
			}
			for _, v := range all {
				if v.Stable {
					return v.Version, nil
				}
			}
			return "", errors.New("fabric lists no stable " + kind)
		}
		loaderVersion, err := latest("loader")
		if err != nil {
			return out, err
		}
		installer, err := latest("installer")
		if err != nil {
			return out, err
		}
		out.Build = loaderVersion
		// Fabric publishes no hash for this file.
		out.Jar = nodeproto.Download{URL: c.from.Fabric + "/v2/versions/loader/" + url.PathEscape(version) + "/" +
			url.PathEscape(loaderVersion) + "/" + url.PathEscape(installer) + "/server/jar"}
	default:
		return out, httpx.Invalid("unknown_loader", "this loader is not supported yet")
	}
	if out.Jar.URL == "" {
		return out, errUnknownVersion
	}
	if loader == "quilt" || loader == "neoforge" || loader == "forge" {
		out.Setup = &nodeproto.Setup{Kind: loader, Game: version, Loader: out.Build}
	}
	return out, nil
}

// jre is the Temurin runtime of a major version for the architecture of a node.
func (c catalogue) jre(ctx context.Context, major int, arch string) (nodeproto.Download, error) {
	machine := map[string]string{"amd64": "x64", "arm64": "aarch64"}[arch]
	if machine == "" {
		return nodeproto.Download{}, httpx.Invalid("unsupported_node", "the node's processor is not supported")
	}
	var found []struct {
		Binary struct {
			Package struct {
				Link     string `json:"link"`
				Checksum string `json:"checksum"`
			} `json:"package"`
		} `json:"binary"`
	}
	for _, kind := range []string{"jre", "jdk"} { // Java 16, which 1.17 needs, only comes with the compiler
		address := fmt.Sprintf("%s/v3/assets/latest/%d/hotspot?architecture=%s&image_type=%s&os=linux", c.from.Adoptium, major, machine, kind)
		if err := c.get(ctx, address, &found); err != nil {
			return nodeproto.Download{}, err
		}
		if len(found) > 0 {
			break
		}
	}
	if len(found) == 0 {
		return nodeproto.Download{}, errors.New("no Java " + fmt.Sprint(major) + " for " + machine)
	}
	return nodeproto.Download{URL: found[0].Binary.Package.Link, SHA256: found[0].Binary.Package.Checksum}, nil
}
