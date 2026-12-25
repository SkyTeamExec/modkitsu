package main

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/UnknowUser0/modkitsu/platform/testkit"
	"github.com/UnknowUser0/modkitsu/platform/testkit/svctest"
)

func TestWorker(t *testing.T) {
	clamd := fakeClamd(t)
	s := settings{S3Endpoint: testkit.S3(t), S3AccessKey: testkit.S3AccessKey, S3SecretKey: testkit.S3SecretKey,
		Quarantine: "quarantine", ClamdAddr: clamd, YaraRules: "rules/modkitsu.yar", MaxBytes: 1 << 20, Timeout: defaultTimeout}
	def, err := newService(s)
	if err != nil {
		t.Fatal(err)
	}
	app := svctest.Service(t, def)

	client, err := minio.New(strings.TrimPrefix(s.S3Endpoint, "http://"),
		&minio.Options{Creds: credentials.NewStaticV4(s.S3AccessKey, s.S3SecretKey, "")})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.MakeBucket(context.Background(), "quarantine", minio.MakeBucketOptions{}); err != nil {
		t.Fatal(err)
	}
	put := func(data []byte) target {
		h := sha512.Sum512(data)
		sum := hex.EncodeToString(h[:])
		if _, err := client.PutObject(context.Background(), "quarantine", "blobs/"+sum, bytes.NewReader(data),
			int64(len(data)), minio.PutObjectOptions{}); err != nil {
			t.Fatal(err)
		}
		return target{uuid.New(), uuid.New(), uuid.New(), sum, "a.jar", int64(len(data))}
	}
	verdictOf := func(x target) string {
		return app.Str(t, "SELECT coalesce((SELECT verdict FROM scans WHERE upload_id = $1), '')", x.UploadID)
	}
	await := func(x target, want string) {
		t.Helper()
		svctest.Eventually(t, "verdict "+want, func() bool { return verdictOf(x) == want })
	}

	clean := put(zipOf(t, entry{name: "a", data: []byte("x")}))
	app.Publish(t, fileUploaded, clean)
	await(clean, verdictClean)

	bad := put([]byte("VIRUS"))
	app.Publish(t, fileUploaded, bad)
	await(bad, verdictMalicious)
	// The same hash again is rejected from the list, even without the object.
	again := bad
	again.UploadID = uuid.New()
	if err := client.RemoveObject(context.Background(), "quarantine", "blobs/"+bad.SHA512, minio.RemoveObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	app.Publish(t, fileUploaded, again)
	await(again, verdictMalicious)
	if got := app.Str(t, "SELECT rule FROM scan_findings WHERE upload_id = $1", again.UploadID); got != "blocked_hash" {
		t.Errorf("rule = %s", got)
	}

	// A scanner that cannot answer leaves no verdict and announces nothing.
	broken := put([]byte("BROKEN"))
	app.Publish(t, fileUploaded, broken)
	svctest.Eventually(t, "scan to be recorded", func() bool {
		return app.Str(t, "SELECT count(*)::text FROM scans WHERE upload_id = $1", broken.UploadID) == "1"
	})
	events := func(x target) string {
		return app.Str(t, "SELECT count(*)::text FROM outbox WHERE subject = $1 AND payload->'data'->>'upload_id' = $2",
			scanCompleted, x.UploadID.String())
	}
	if verdictOf(broken) != "" || events(broken) != "0" || events(clean) != "1" {
		t.Errorf("broken: %q %s, clean: %s", verdictOf(broken), events(broken), events(clean))
	}

	// An operator lifts a false positive; the next scan judges the file again.
	ctx := context.Background()
	if unblock(ctx, app.App, []string{bad.SHA512}) == nil || unblock(ctx, app.Pool, []string{bad.SHA512, " "}) == nil {
		t.Error("unblocked without a reason")
	}
	if unblock(ctx, app.Pool, []string{clean.SHA512, "why"}) == nil {
		t.Error("unblocked a hash that is not blocked")
	}
	if err := unblock(ctx, app.Pool, []string{bad.SHA512, "rule was wrong"}); err != nil {
		t.Fatal(err)
	}
	if got := app.Str(t, "SELECT count(*)::text FROM hash_verdicts WHERE sha512 = $1", bad.SHA512); got != "0" {
		t.Error("the hash is still blocked")
	}
	if got := app.Str(t, "SELECT payload->'data'->>'sha512' FROM outbox WHERE subject = $1", hashUnblocked); got != bad.SHA512 {
		t.Errorf("unblock event = %s", got)
	}
	if got := app.Str(t, "SELECT action || ':' || reason FROM audit_log WHERE sha512 = $1", bad.SHA512); got != "hash.unblock:rule was wrong" {
		t.Errorf("audit = %s", got)
	}
	if _, err := app.Pool.Exec(ctx, "DELETE FROM audit_log"); err == nil {
		t.Error("the audit log can be changed")
	}
	svctest.AppendOnly(t, app.App, "audit_log")

	if err := rescan(context.Background(), app.App, nil); err != nil {
		t.Fatal(err)
	}
	svctest.Eventually(t, "rescan", func() bool { return events(clean) == "2" })
}
