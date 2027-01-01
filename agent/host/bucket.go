package host

// A copy of each snapshot in a bucket of the owner's own: Amazon S3, Cloudflare R2 or anything
// that speaks like them. The keys are in a file on the node that only root reads, and never leave it.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type Bucket struct {
	Endpoint string `json:"endpoint"` // https://<account>.r2.cloudflarestorage.com
	Region   string `json:"region"`   // empty: auto, as R2 has it
	Name     string `json:"bucket"`
	Prefix   string `json:"prefix"`
	KeyID    string `json:"access_key_id"`
	Secret   string `json:"secret_access_key"`
}

var (
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	keyPrefix  = regexp.MustCompile(`^([A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*)?$`)
)

// loadBucket reads the file if there is one; without it snapshots stay on the node only.
func loadBucket(path string) (*Bucket, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b Bucket
	if err := json.Unmarshal(raw, &b); err != nil {
		// Not with what the file holds: it has the keys.
		return nil, fmt.Errorf("%s is not valid JSON", path)
	}
	u, err := url.Parse(b.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || !bucketName.MatchString(b.Name) ||
		!keyPrefix.MatchString(b.Prefix) || b.KeyID == "" || b.Secret == "" {
		return nil, fmt.Errorf("%s: endpoint (https), bucket, access_key_id and secret_access_key are needed", path)
	}
	if b.Region == "" {
		b.Region = "auto"
	}
	return &b, nil
}

func mac(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// sign adds the headers of AWS Signature Version 4 to a request whose path needs no escaping.
func (b Bucket) sign(req *http.Request, bodyHash string, at time.Time) {
	stamp := at.UTC().Format("20060102T150405Z")
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", bodyHash)
	const signed = "host;x-amz-content-sha256;x-amz-date"
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), req.URL.Query().Encode(),
		"host:" + req.URL.Host, "x-amz-content-sha256:" + bodyHash, "x-amz-date:" + stamp, "", signed, bodyHash}, "\n")
	scope := stamp[:8] + "/" + b.Region + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	key := mac(mac(mac(mac([]byte("AWS4"+b.Secret), stamp[:8]), b.Region), "s3"), "aws4_request")
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+b.KeyID+"/"+scope+", SignedHeaders="+signed+
		", Signature="+hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hex.EncodeToString(sum[:]))))
}

// put sends an open file under key.
// shortcut: one request, which a bucket takes up to 5 GB; parts when snapshots grow past that.
func (b Bucket) put(ctx context.Context, key string, f fs.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if b.Prefix != "" {
		key = b.Prefix + "/" + key
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, strings.TrimSuffix(b.Endpoint, "/")+"/"+b.Name+"/"+key, f)
	if err != nil {
		return err
	}
	req.ContentLength = info.Size()
	// The way there is encrypted, so the file is not read twice to sum it.
	b.sign(req, "UNSIGNED-PAYLOAD", time.Now())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the bucket answered %s", res.Status)
	}
	return nil
}

// copy sends files of the folder dir under under/. Nothing outside the folder can be opened.
func (b Bucket) copy(ctx context.Context, dir, under string, files ...string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, name := range files {
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		err = b.put(ctx, under+"/"+name, f)
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
