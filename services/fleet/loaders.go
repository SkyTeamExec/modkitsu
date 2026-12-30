package main

// Where the server software of each loader, and the Java it needs, come from.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/UnknowUser0/modkitsu/platform/httpx"
	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

// Sources are the metadata APIs; tests point them elsewhere.
type Sources struct{ Mojang, Paper, Fabric, Adoptium string }

var upstream = Sources{
	Mojang:   "https://piston-meta.mojang.com",
	Paper:    "https://fill.papermc.io",
	Fabric:   "https://meta.fabricmc.net",
	Adoptium: "https://api.adoptium.net",
}

type loaderInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var loaderList = []loaderInfo{{"vanilla", "Vanilla"}, {"paper", "Paper"}, {"fabric", "Fabric"}}

type gameVersion struct {
	ID     string `json:"id"`
	Stable bool   `json:"stable"`
}

// install is what a node is told to fetch for one loader and version.
type install struct {
	Build     string             `json:"build"`
	Jar       nodeproto.Download `json:"jar"`
	JavaMajor int                `json:"java_major"`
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
	case "paper":
		// The keys are families, such as "1.21", and their order matters.
		var m struct {
			Versions json.RawMessage `json:"versions"`
		}
		if err := c.get(ctx, c.from.Paper+"/v3/projects/paper", &m); err != nil {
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
	case "fabric":
		var all []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		}
		err := c.get(ctx, c.from.Fabric+"/v2/versions/game", &all)
		for _, v := range all {
			out = append(out, gameVersion{v.Version, v.Stable})
		}
		return out, err
	}
	return nil, httpx.ErrNotFound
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
	case "paper":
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
		if err := c.get(ctx, c.from.Paper+"/v3/projects/paper/versions/"+url.PathEscape(version)+"/builds/latest", &b); err != nil {
			return out, err
		}
		d := b.Downloads["server:default"]
		out.Build = fmt.Sprintf("%d %s", b.ID, strings.ToLower(b.Channel))
		out.Jar = nodeproto.Download{URL: d.URL, SHA256: d.Checksums.SHA256}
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
	address := fmt.Sprintf("%s/v3/assets/latest/%d/hotspot?architecture=%s&image_type=jre&os=linux", c.from.Adoptium, major, machine)
	if err := c.get(ctx, address, &found); err != nil {
		return nodeproto.Download{}, err
	}
	if len(found) == 0 {
		return nodeproto.Download{}, errors.New("no Java " + fmt.Sprint(major) + " for " + machine)
	}
	return nodeproto.Download{URL: found[0].Binary.Package.Link, SHA256: found[0].Binary.Package.Checksum}, nil
}
