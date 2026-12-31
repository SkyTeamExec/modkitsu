package main

import (
	"os"
	"strings"
	"testing"
)

func TestTheImageBuildsWithTheSameGo(t *testing.T) {
	b, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "GOTOOLCHAIN="+toolchain+" ") {
		t.Fatalf("the Dockerfile does not build the agent with %s", toolchain)
	}
}
