package host

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The example "GET Bucket lifecycle" of Amazon's description of Signature Version 4.
func TestSignsAsAmazonSays(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/?lifecycle", nil)
	if err != nil {
		t.Fatal(err)
	}
	b := Bucket{Region: "us-east-1", KeyID: "AKIAIOSFODNN7EXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	b.sign(req, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	if got := req.Header.Get("Authorization"); !strings.HasSuffix(got, "Signature=fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543") ||
		!strings.Contains(got, "SignedHeaders=host;x-amz-content-sha256;x-amz-date,") {
		t.Fatalf("Authorization = %s", got)
	}
}

func TestCopiesToTheBucket(t *testing.T) {
	var path, body, auth string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent, _ := io.ReadAll(r.Body)
		path, body, auth = r.Method+" "+r.URL.Path, string(sent), r.Header.Get("Authorization")
		if strings.Contains(r.URL.Path, "refused") {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer s.Close()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(file, []byte("zipped"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := Bucket{Endpoint: s.URL, Region: "auto", Name: "backups", Prefix: "mc", KeyID: "id", Secret: "secret"}
	if err := b.copy(t.Context(), dir, "server", "a.zip"); err != nil {
		t.Fatal(err)
	}
	if path != "PUT /backups/mc/server/a.zip" || body != "zipped" || !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=id/") {
		t.Fatalf("%q %q %q", path, body, auth)
	}
	if err := b.copy(t.Context(), dir, "refused", "a.zip"); err == nil {
		t.Fatal("a refusal passed for success")
	}
}

func TestBucketFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bucket.json")
	if b, err := loadBucket(path); b != nil || err != nil {
		t.Fatalf("without a file: %v %v", b, err)
	}
	good := `{"endpoint":"https://x.r2.cloudflarestorage.com","bucket":"b","access_key_id":"i","secret_access_key":"s"}`
	write := func(text string, mode os.FileMode) {
		t.Helper()
		_ = os.Remove(path)
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(good, 0o600)
	if b, err := loadBucket(path); err != nil || b.Region != "auto" {
		t.Fatalf("%+v %v", b, err)
	}
	for _, bad := range []string{`{`, `{}`, strings.Replace(good, "https:", "http:", 1), strings.Replace(good, `"b"`, `"b/../c"`, 1)} {
		write(bad, 0o600)
		if _, err := loadBucket(path); err == nil {
			t.Fatalf("taken: %s", bad)
		}
	}
}
