package main

import (
	"bytes"
	"errors"
	"flag"
	"hash/crc32"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func emptyEnv(string) string { return "" }

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want config
	}{
		{
			name: "defaults",
			args: []string{"w4-init", "mycart"},
			want: config{
				dir:        "mycart",
				name:       "mycart",
				title:      "mycart",
				hostname:   defaultHostname,
				serverPath: defaultServerPath,
				backupPath: defaultBackupPath,
			},
		},
		{
			name: "trailing slash",
			args: []string{"w4-init", "games/mycart/"},
			want: config{
				dir:        "games/mycart/",
				name:       "mycart",
				title:      "mycart",
				hostname:   defaultHostname,
				serverPath: defaultServerPath,
				backupPath: defaultBackupPath,
			},
		},
		{
			name: "overrides",
			args: []string{"w4-init", "-title", "My Cart", "-hostname", "example.com", "-server-path", "/srv", "-backup-path", "/tmp/x", "mycart"},
			want: config{
				dir:        "mycart",
				name:       "mycart",
				title:      "My Cart",
				hostname:   "example.com",
				serverPath: "/srv",
				backupPath: "/tmp/x",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parse(tt.args, io.Discard, emptyEnv)
			if err != nil {
				t.Fatalf("parse(%q) error: %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("parse(%q) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}

	t.Run("no name", func(t *testing.T) {
		if _, err := parse([]string{"w4-init"}, io.Discard, emptyEnv); err == nil {
			t.Error("expected an error")
		}
	})

	t.Run("empty name", func(t *testing.T) {
		if _, err := parse([]string{"w4-init", ""}, io.Discard, emptyEnv); err == nil {
			t.Error("expected an error")
		}
	})

	t.Run("degenerate name", func(t *testing.T) {
		for _, dir := range []string{"foo/..", "foo/../.."} {
			if _, err := parse([]string{"w4-init", dir}, io.Discard, emptyEnv); err == nil {
				t.Errorf("parse(%q) expected an error", dir)
			}
		}
	})

	t.Run("unknown flag", func(t *testing.T) {
		if _, err := parse([]string{"w4-init", "-nope", "mycart"}, io.Discard, emptyEnv); err == nil {
			t.Error("expected an error")
		}
	})

	t.Run("help", func(t *testing.T) {
		_, err := parse([]string{"w4-init", "-h"}, io.Discard, emptyEnv)
		if !errors.Is(err, flag.ErrHelp) {
			t.Errorf("parse(-h) error = %v, want flag.ErrHelp", err)
		}
	})

	t.Run("usage uses argv0", func(t *testing.T) {
		var stderr bytes.Buffer

		_, err := parse([]string{"custom-name", "-h"}, &stderr, emptyEnv)
		if !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("parse(-h) error = %v, want flag.ErrHelp", err)
		}

		if !strings.Contains(stderr.String(), "Usage: custom-name") {
			t.Errorf("usage = %q, want it to start with %q", stderr.String(), "Usage: custom-name")
		}
	})
}

func TestParseEnvDefaults(t *testing.T) {
	env := map[string]string{
		"W4_INIT_HOSTNAME":    "env.example.com",
		"W4_INIT_SERVER_PATH": "/srv/env",
		"W4_INIT_BACKUP_PATH": "/env/backups",
	}
	getenv := func(key string) string { return env[key] }

	check := func(t *testing.T, getenv func(string) string, args []string, want config) {
		t.Helper()

		got, err := parse(args, io.Discard, getenv)
		if err != nil {
			t.Fatal(err)
		}

		if got != want {
			t.Errorf("parse(%q) = %+v, want %+v", args, got, want)
		}
	}

	t.Run("env overrides constants", func(t *testing.T) {
		check(t, getenv, []string{"w4-init", "mycart"}, config{
			dir:        "mycart",
			name:       "mycart",
			title:      "mycart",
			hostname:   "env.example.com",
			serverPath: "/srv/env",
			backupPath: "/env/backups",
		})
	})

	t.Run("flags override env", func(t *testing.T) {
		check(t, getenv, []string{"w4-init", "-hostname", "flag.example.com", "-server-path", "/srv/flag", "-backup-path", "/flag/backups", "mycart"}, config{
			dir:        "mycart",
			name:       "mycart",
			title:      "mycart",
			hostname:   "flag.example.com",
			serverPath: "/srv/flag",
			backupPath: "/flag/backups",
		})
	})

	t.Run("empty env uses constants", func(t *testing.T) {
		check(t, emptyEnv, []string{"w4-init", "mycart"}, config{
			dir:        "mycart",
			name:       "mycart",
			title:      "mycart",
			hostname:   defaultHostname,
			serverPath: defaultServerPath,
			backupPath: defaultBackupPath,
		})
	})
}

func TestRun(t *testing.T) {
	t.Run("creates cart", func(t *testing.T) {
		t.Chdir(t.TempDir())

		if err := run([]string{"w4-init", "games/mycart"}, io.Discard, emptyEnv); err != nil {
			t.Fatal(err)
		}

		// run leaves the working directory inside the generated cart.
		for _, name := range []string{
			".gitignore",
			"Makefile",
			"README.md",
			"build.zig",
			"build.zig.zon",
			"src/main.zig",
		} {
			if _, err := os.ReadFile(name); err != nil {
				t.Errorf("generated file %s: %v", name, err)
			}
		}

		makefile, err := os.ReadFile("Makefile")
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(string(makefile), `NAME="mycart"`) {
			t.Errorf("Makefile NAME = %q, want %q", makefile, `NAME="mycart"`)
		}

		zon, err := os.ReadFile("build.zig.zon")
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(string(zon), ".name = .mycart,") {
			t.Errorf("build.zig.zon missing .mycart name:\n%s", zon)
		}

		if !strings.Contains(string(zon), ".fingerprint = 0x") {
			t.Errorf("build.zig.zon missing fingerprint:\n%s", zon)
		}
	})

	t.Run("existing dir", func(t *testing.T) {
		t.Chdir(t.TempDir())

		if err := os.Mkdir("mycart", 0o755); err != nil {
			t.Fatal(err)
		}

		err := run([]string{"w4-init", "mycart"}, io.Discard, emptyEnv)
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Errorf("run(mycart) error = %v, want an already-exists error", err)
		}
	})

	t.Run("help", func(t *testing.T) {
		t.Chdir(t.TempDir())

		if err := run([]string{"w4-init", "-h"}, io.Discard, emptyEnv); err != nil {
			t.Fatal(err)
		}

		if _, err := os.Stat("mycart"); !os.IsNotExist(err) {
			t.Errorf("run(-h) created a directory: %v", err)
		}
	})
}

func TestZigIdentifier(t *testing.T) {
	tests := []struct {
		name, want string
	}{
		{"mycart", "mycart"},
		{"my-cart", "my_cart"},
		{"My Cart", "My_Cart"},
		{"123", "_123"},
		{"foo.bar", "foo_bar"},
		{"café", "caf__"},
		{"_foo", "_foo"},
		{"abcdefghijklmnopqrstuvwxyz1234567890", "abcdefghijklmnopqrstuvwxyz123456"},
		{"12345678901234567890123456789012", "_1234567890123456789012345678901"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := zigIdentifier(tt.name); got != tt.want {
				t.Errorf("zigIdentifier(%q) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

func TestNewZON(t *testing.T) {
	zon, err := newZON("my-cart")
	if err != nil {
		t.Fatal(err)
	}

	if zon.name != ".my_cart" {
		t.Errorf("name = %q, want %q", zon.name, ".my_cart")
	}

	v, err := strconv.ParseUint(zon.fingerprint, 0, 64)
	if err != nil {
		t.Fatalf("fingerprint %q: %v", zon.fingerprint, err)
	}

	id := uint32(v)
	checksum := uint32(v >> 32)

	if id == 0 || id == 0xffffffff {
		t.Errorf("id = %d, want a value in [1, 0xffffffff)", id)
	}

	if want := crc32.ChecksumIEEE([]byte("my_cart")); checksum != want {
		t.Errorf("checksum = %#x, want %#x", checksum, want)
	}
}

func TestEmbeddedContent(t *testing.T) {
	want := []string{
		".gitignore",
		"Makefile",
		"README.md",
		"build.zig",
		"build.zig.zon",
		"src",
	}

	entries, err := content.ReadDir("content")
	if err != nil {
		t.Fatal(err)
	}

	var got []string

	for _, e := range entries {
		got = append(got, e.Name())
	}

	slices.Sort(got)
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Errorf("embedded files = %v, want %v", got, want)
	}

	if _, err := content.ReadFile("content/src/main.zig"); err != nil {
		t.Errorf("content/src/main.zig not embedded: %v", err)
	}
}

func TestReplacer(t *testing.T) {
	cfg := config{
		dir:        "games/mycart",
		name:       "mycart",
		title:      "My Cart",
		hostname:   "example.com",
		serverPath: "/srv/games",
		backupPath: "/backups",
		zon: ZON{
			name:        ".mycart",
			fingerprint: "0xdb8d6832bd52cc96",
		},
	}

	tests := []struct {
		name    string
		want    []string
		notWant []string
	}{
		{
			name: "Makefile",
			want: []string{
				`TITLE="My Cart"`,
				`NAME="mycart"`,
				`HOSTNAME=example.com`,
				`SERVER_PATH=/srv/games`,
				`BACKUP_PATH=/backups`,
			},
			notWant: []string{
				"games/mycart",
				`NAME=w4-zig-cart`,
				`HOSTNAME=localhost`,
				`BACKUP_PATH=/tmp/`,
			},
		},
		{
			name:    "README.md",
			want:    []string{"# mycart :zap:"},
			notWant: []string{"w4-zig-cart", "games/mycart"},
		},
		{
			name: "build.zig.zon",
			want: []string{
				`.name = .mycart,`,
				`.fingerprint = 0xdb8d6832bd52cc96,`,
			},
			notWant: []string{".w4_zig_cart", "0xd686ee44599802d1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := content.ReadFile("content/" + tt.name)
			if err != nil {
				t.Fatal(err)
			}

			got := string(replacer(cfg, tt.name, data))

			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("replacer(%s) missing %q", tt.name, want)
				}
			}

			for _, notWant := range tt.notWant {
				if strings.Contains(got, notWant) {
					t.Errorf("replacer(%s) still contains %q", tt.name, notWant)
				}
			}
		})
	}

	t.Run("unmodified", func(t *testing.T) {
		data, err := content.ReadFile("content/build.zig")
		if err != nil {
			t.Fatal(err)
		}

		if got := replacer(cfg, "build.zig", data); !slices.Equal(got, data) {
			t.Error("replacer modified build.zig")
		}
	})
}

func TestReplaceZONValue(t *testing.T) {
	data := []byte(".{\n    .name = .old_name,\n    .fingerprint = 0xold, // note\n}\n")

	got := replaceZONValue(data, ".name = ", ".new_name")
	got = replaceZONValue(got, ".fingerprint = ", "0xnew")

	want := ".{\n    .name = .new_name,\n    .fingerprint = 0xnew, // note\n}\n"
	if string(got) != want {
		t.Errorf("replaceZONValue() = %q, want %q", got, want)
	}

	t.Run("no comma", func(t *testing.T) {
		data := []byte(".{\n    .name = .old_name\n}\n")

		if got := replaceZONValue(data, ".name = ", ".new_name"); !slices.Equal(got, data) {
			t.Errorf("replaceZONValue() = %q, want it unchanged", got)
		}
	})
}
