package host

import (
	"archive/zip"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/nodeproto"
)

func TestShare(t *testing.T) {
	h, id, _ := filesHost(t)
	ctx := context.Background()
	for name, text := range map[string]string{
		"config/create-common.toml":        "speed = 4",
		"config/jei/blacklist.cfg":         "",
		"config/create-server.toml":        "the game sends these itself",
		"config/discord-bot.toml":          "channel = 5",
		"config/stats.toml":                `password = "hunter2hunter2"`,
		"config/hook.json":                 `{"url":"https://discord.com/api/webhooks/1/abc"}`,
		"config/run.sh":                    "rm -rf /",
		"kubejs/startup_scripts/items.js":  "// items",
		"kubejs/client_scripts/jei.js":     "// jei",
		"kubejs/server_scripts/secrets.js": "// stays here",
		"kubejs/assets/a/lang/en_us.json":  "{}",
		"defaultconfigs/x.toml":            "a = 1",
		"server.properties":                "rcon.password=hunter2hunter2",
		"world/level.dat":                  "x",
	} {
		if err := h.WriteFile(ctx, id, name, strings.NewReader(text)); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // the second time replaces the first
		out, err := h.Files(ctx, nodeproto.FileOp{ID: id, Op: "share", To: ".client-files.zip"})
		if err != nil {
			t.Fatal(err)
		}
		shared := out.(nodeproto.Shared)
		slices.Sort(shared.KeptBack)
		if got := strings.Join(shared.KeptBack, ","); got != "config/discord-bot.toml,config/hook.json,config/stats.toml" {
			t.Fatal(got)
		}
	}
	root, err := h.root(id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	z, err := zip.OpenReader(root.Name() + "/.client-files.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = z.Close() }()
	var got []string
	for _, f := range z.File {
		got = append(got, f.Name)
	}
	slices.Sort(got)
	want := "config/create-common.toml,config/jei/blacklist.cfg,defaultconfigs/x.toml,kubejs/assets/a/lang/en_us.json,kubejs/client_scripts/jei.js,kubejs/startup_scripts/items.js"
	if strings.Join(got, ",") != want {
		t.Fatal(got)
	}
	// Only the name of that file: the node writes nowhere else this way.
	if _, err := h.Files(ctx, nodeproto.FileOp{ID: id, Op: "share", To: "server.properties"}); err == nil {
		t.Fatal("overwrote a file of the server")
	}
}
