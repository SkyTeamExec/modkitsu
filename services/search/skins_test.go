package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UnknowUser0/modkitsu/platform/auth"
)

func TestPublicSkins(t *testing.T) {
	picture := func(w, h int) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	var asked []string
	var listKey, textureKey string
	var one sync.Mutex // the pictures are asked for side by side
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		one.Lock()
		defer one.Unlock()
		switch r.URL.Path {
		case "/v2/skins":
			asked, listKey = append(asked, r.URL.RawQuery), r.Header.Get("Authorization")
			_, _ = io.WriteString(w, `{"success":true,"skins":[
				{"name":"Fox","texture":"aa1"},
				{"name":"UsedSock","texture":"aa2"},
				{"texture":"aa3"},
				{"name":"Red fox","texture":"aa1"},
				{"name":"Big FOX","texture":"bad"},
				{"name":"fox gone","texture":"404"},
				{"name":"fox out","texture":"../secret"},
				{"name":"Snow fox","texture":"aa4"}],
				"pagination":{"next":{"after":"0123456789abcdef0123456789abcdef"}}}`)
		case "/texture/aa1", "/texture/aa2", "/texture/aa4":
			textureKey += r.Header.Get("Authorization")
			_, _ = w.Write(picture(64, 64))
		case "/texture/bad":
			_, _ = w.Write(picture(128, 128))
		case "/texture/404":
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("asked for %s", r.URL.Path)
		}
	}))
	defer fake.Close()
	a := &api{gallery: newGallery(fake.URL, fake.URL, "secret")}
	mux := http.NewServeMux()
	a.registerContent(mux, &auth.Middleware{Name: "search"})
	get := func(query string, status int) (names []string, next string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/content/skins"+query, nil))
		if rec.Code != status {
			t.Fatalf("%s = %d %s", query, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Error("tells the key")
		}
		var out struct {
			Items []struct{ Name, PNG string }
			Next  string
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		for _, i := range out.Items {
			if _, err := base64.StdEncoding.DecodeString(i.PNG); err != nil || i.PNG == "" {
				t.Errorf("%s has no picture", i.Name)
			}
			names = append(names, i.Name)
		}
		return names, out.Next
	}

	names, next := get("?q=fox", 200)
	if !slices.Equal(names, []string{"Fox", "Snow fox"}) || next != "0123456789abcdef0123456789abcdef" {
		t.Errorf("got %q, next %q", names, next)
	}
	if listKey != "Bearer secret" || textureKey != "" {
		t.Errorf("the key goes to the list only: %q, %q", listKey, textureKey)
	}
	get("?q=fox", 200)
	if len(asked) != 1 || asked[0] != "filter=fox&size=32" {
		t.Errorf("asked %q", asked)
	}
	// Without a word, whatever has a name.
	if names, _ := get("", 200); !slices.Equal(names, []string{"Fox", "UsedSock", "Snow fox"}) {
		t.Errorf("got %q", names)
	}
	get("?after=../x", 422)
	get("?q="+strings.Repeat("a", 33), 422)
}
