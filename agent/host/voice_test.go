package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVoiceChatUsesThePortOfItsServer(t *testing.T) {
	const config = "config/voicechat/voicechat-server.properties"
	for _, c := range []struct{ name, file, content, want string }{
		{"no voice chat", "mods/sodium.jar", "", ""},
		{"before its first start", "mods/voicechat-fabric-1.21.1-2.6.0.jar", "", "port=-1\n"},
		{"as it comes", config, "# Voice\nport=24454\nmtu_size=1024\n", "# Voice\nmtu_size=1024\nport=-1\n"},
		{"moved already", config, "port=-1\nmtu_size=1024\n", "port=-1\nmtu_size=1024\n"},
		{"a port of their own", config, "port=30000\n", "port=30000\n"},
		{"an address of their own", config, "port=24454\nvoice_host=voice.example.net\n", "port=24454\nvoice_host=voice.example.net\n"},
	} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, c.file)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.content), 0o600); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := voicePort(root); err != nil {
			t.Fatal(err)
		}
		_ = root.Close()
		if got, _ := os.ReadFile(filepath.Join(dir, config)); string(got) != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
