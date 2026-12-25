package main

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
)

// classFacts is what the constant pool of a class reveals about its behaviour.
// ponytail: reflection and encrypted strings hide from this; review, ClamAV and
// YARA are the other lines of defence.
type classFacts struct {
	strings []string // every UTF-8 constant
	classes []string // referenced classes, as "java/lang/Runtime"
	members []string // referenced fields and methods, as "java/lang/Runtime.exec"
}

var errBadClass = errors.New("malformed class file")

// analyzeClass reads only the constant pool, and trusts none of it.
func analyzeClass(b []byte) (classFacts, error) {
	var f classFacts
	if len(b) < 10 || binary.BigEndian.Uint32(b) != 0xcafebabe {
		return f, errBadClass
	}
	count := int(binary.BigEndian.Uint16(b[8:]))
	type constant struct {
		tag  byte
		a, b uint16
		s    string
	}
	pool := make([]constant, count)
	b = b[10:]
	take := func(n int) []byte {
		if n > len(b) {
			return nil
		}
		v := b[:n]
		b = b[n:]
		return v
	}
	for i := 1; i < count; i++ {
		t := take(1)
		if t == nil {
			return f, errBadClass
		}
		c := constant{tag: t[0]}
		var size int
		switch c.tag {
		case 1:
			n := take(2)
			if n == nil {
				return f, errBadClass
			}
			s := take(int(binary.BigEndian.Uint16(n)))
			if s == nil {
				return f, errBadClass
			}
			c.s = string(s)
			f.strings = append(f.strings, c.s)
		case 7, 8, 16, 19, 20:
			size = 2
		case 15:
			size = 3
		case 3, 4, 9, 10, 11, 12, 17, 18:
			size = 4
		case 5, 6:
			size = 8
		default:
			return f, errBadClass
		}
		v := take(size)
		if v == nil {
			return f, errBadClass
		}
		if size >= 2 {
			c.a = binary.BigEndian.Uint16(v)
		}
		if size == 4 {
			c.b = binary.BigEndian.Uint16(v[2:])
		}
		pool[i] = c
		if size == 8 {
			i++ // long and double take two slots
		}
	}
	at := func(i uint16, tag byte) (constant, bool) {
		if int(i) >= len(pool) || pool[i].tag != tag {
			return constant{}, false
		}
		return pool[i], true
	}
	className := func(i uint16) (string, bool) {
		c, ok := at(i, 7)
		if !ok {
			return "", false
		}
		n, ok := at(c.a, 1)
		return n.s, ok
	}
	for _, c := range pool {
		switch c.tag {
		case 7:
			if n, ok := at(c.a, 1); ok {
				f.classes = append(f.classes, n.s)
			}
		case 9, 10, 11:
			owner, ok1 := className(c.a)
			nt, ok2 := at(c.b, 12)
			name, ok3 := at(nt.a, 1)
			if !ok1 || !ok2 || !ok3 {
				return f, errBadClass
			}
			f.members = append(f.members, owner+"."+name.s)
		}
	}
	return f, nil
}

func containsAny(in []string, parts ...string) bool {
	return slices.ContainsFunc(in, func(s string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(s, p) })
	})
}

// classRules are suspicions for a moderator, never a reason to reject by itself.
func classRules(f classFacts) (rules []string) {
	has := func(in []string, values ...string) bool {
		return slices.ContainsFunc(in, func(s string) bool { return slices.Contains(values, s) })
	}
	network := has(f.classes, "java/net/URL", "java/net/URLConnection", "java/net/HttpURLConnection", "java/net/http/HttpClient", "java/net/Socket") ||
		slices.ContainsFunc(f.strings, func(s string) bool { return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") })
	if has(f.classes, "java/lang/ProcessBuilder") || has(f.members, "java/lang/Runtime.exec") {
		rules = append(rules, "process_execution")
	}
	if network && (has(f.classes, "java/net/URLClassLoader") || containsAny(f.members, ".defineClass", ".defineHiddenClass")) {
		rules = append(rules, "remote_code")
	}
	// The intermediary and Mojang names of the call that returns the session token.
	token := containsAny(f.members, ".getAccessToken", ".method_1674")
	if containsAny(f.strings, "launcher_accounts.json", "launcher_profiles.json", "leveldb", "Login Data") || (token && network) {
		rules = append(rules, "credential_access")
	}
	if containsAny(f.strings, "discord.com/api/webhooks", "discordapp.com/api/webhooks", "api.telegram.org/bot") {
		rules = append(rules, "webhook")
	}
	return rules
}
