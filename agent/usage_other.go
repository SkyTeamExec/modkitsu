//go:build !linux

package main

import "github.com/UnknowUser0/modkitsu/platform/nodeproto"

// Nodes run Linux; this only lets the module build elsewhere.
var umask = func(int) int { return 0 }

func usage() nodeproto.Usage { return nodeproto.Usage{} }
