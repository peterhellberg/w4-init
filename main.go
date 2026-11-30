package main

import (
	"bufio"
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed content/.gitignore content/Makefile content/README.md content/build.zig content/build.zig.zon content/src
var content embed.FS

const (
	defaultHostname   = "play.c7.se"
	defaultServerPath = "/var/www/play.c7.se"
	defaultBackupPath = "/run/user/1000/gvfs/smb-share:server=diskstation.local,share=backups/Code/Fantasy/WASM-4"
)

type config struct {
	dir        string
	name       string
	title      string
	hostname   string
	serverPath string
	backupPath string
	zon        ZON
}

type ZON struct {
	name        string
	fingerprint string
}

func main() {
	if err := run(os.Args, os.Stderr, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}

func parse(args []string, stderr io.Writer, getenv func(string) string) (config, error) {
	var cfg config

	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)

	flags.SetOutput(stderr)

	flags.Usage = func() {
		format := "Usage: %s [OPTION]... DIRECTORY\n\nOptions:\n"

		fmt.Fprintf(flags.Output(), format, args[0])

		flags.PrintDefaults()
	}

	flags.StringVar(&cfg.title, "title", "", "The title of the WASM-4 cart")
	flags.StringVar(&cfg.hostname, "hostname", envOr(getenv, "W4_INIT_HOSTNAME", defaultHostname), "The hostname to deploy the cart bundle to")
	flags.StringVar(&cfg.serverPath, "server-path", envOr(getenv, "W4_INIT_SERVER_PATH", defaultServerPath), "The path on the server games should be uploaded to")
	flags.StringVar(&cfg.backupPath, "backup-path", envOr(getenv, "W4_INIT_BACKUP_PATH", defaultBackupPath), "The path to backup the cart bundle to")

	if err := flags.Parse(args[1:]); err != nil {
		return cfg, err
	}

	rest := flags.Args()

	// Require a directory name
	if len(rest) < 1 || rest[0] == "" {
		return cfg, fmt.Errorf("no name given as the first argument")
	}

	cfg.dir = rest[0]
	cfg.name = filepath.Base(filepath.Clean(cfg.dir))

	if cfg.name == "." || cfg.name == ".." || cfg.name == string(os.PathSeparator) {
		return cfg, fmt.Errorf("invalid name %q", cfg.dir)
	}

	if cfg.title == "" {
		cfg.title = cfg.name
	}

	return cfg, nil
}

func envOr(getenv func(string) string, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}

	return fallback
}

func run(args []string, stderr io.Writer, getenv func(string) string) error {
	cfg, err := parse(args, stderr, getenv)
	if err != nil {
		// flag.ContinueOnError reports -h/--help as ErrHelp after printing usage.
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}

	// Make sure that dir does not already exist
	if _, err := os.Stat(cfg.dir); err == nil {
		return fmt.Errorf("%q already exists", cfg.dir)
	} else if !os.IsNotExist(err) {
		return err
	}

	zon, err := initZON(cfg.name)
	if err != nil {
		return err
	}

	cfg.zon = zon

	// Create the dir and dir/src
	if err := os.MkdirAll(filepath.Join(cfg.dir, "src"), os.ModePerm); err != nil {
		return err
	}

	// Enter the new directory
	if err := os.Chdir(cfg.dir); err != nil {
		return err
	}

	entries, err := content.ReadDir("content")
	if err != nil {
		return err
	}

	for _, e := range entries {
		if !e.IsDir() {
			if err := writeFile(cfg, e.Name(), replacer); err != nil {
				return err
			}
		} else {
			if e.Name() == "src" {
				srcEntries, err := content.ReadDir("content/src")
				if err != nil {
					return err
				}

				for _, e := range srcEntries {
					if !e.IsDir() {
						if err := writeFile(cfg, "src/"+e.Name(), replacer); err != nil {
							return err
						}
					}
				}
			}
		}
	}

	return nil
}

func writeFile(cfg config, name string, dataFuncs ...dataFunc) error {
	data, err := content.ReadFile("content/" + name)
	if err != nil {
		return fmt.Errorf("writeFile: %w", err)
	}

	for i := range dataFuncs {
		data = dataFuncs[i](cfg, name, data)
	}

	return os.WriteFile(name, data, 0o644)
}

type dataFunc func(config, string, []byte) []byte

func replacer(cfg config, name string, data []byte) []byte {
	switch name {
	case "Makefile":
		data = replaceOne(data, `TITLE="w4-zig-cart"`, `TITLE="`+cfg.title+`"`)
		data = replaceOne(data, `NAME=w4-zig-cart`, `NAME="`+cfg.name+`"`)
		data = replaceOne(data, `HOSTNAME=localhost`, `HOSTNAME=`+cfg.hostname)
		data = replaceOne(data, `SERVER_PATH=~/public_html`, `SERVER_PATH=`+cfg.serverPath)
		data = replaceOne(data, `BACKUP_PATH=/tmp/`, `BACKUP_PATH=`+cfg.backupPath)
		return data
	case "README.md":
		return replaceOne(data, "w4-zig-cart", cfg.name)
	case "build.zig.zon":
		data = replaceZONValue(data, ".name = ", cfg.zon.name)
		data = replaceZONValue(data, ".fingerprint = ", cfg.zon.fingerprint)
		return data
	default:
		return data
	}
}

func replaceOne(data []byte, old, new string) []byte {
	return bytes.Replace(data, []byte(old), []byte(new), 1)
}

func replaceZONValue(data []byte, prefix, value string) []byte {
	lines := bytes.Split(data, []byte("\n"))

	for i, line := range lines {
		text := strings.TrimSpace(string(line))
		if !strings.HasPrefix(text, prefix) {
			continue
		}

		_, after, ok := strings.Cut(strings.TrimPrefix(text, prefix), ",")
		if !ok {
			break
		}

		indent := strings.TrimSuffix(string(line), strings.TrimLeft(string(line), " \t"))
		lines[i] = []byte(indent + prefix + value + "," + after)
		break
	}

	return bytes.Join(lines, []byte("\n"))
}

func initZON(name string) (ZON, error) {
	tmp, err := os.MkdirTemp("", "w4-init-")
	if err != nil {
		return ZON{}, err
	}
	defer os.RemoveAll(tmp)

	cwd, err := os.Getwd()
	if err != nil {
		return ZON{}, err
	}
	defer os.Chdir(cwd)

	tmpDir := filepath.Join(tmp, name)

	if err := os.Mkdir(tmpDir, 0o755); err != nil {
		return ZON{}, err
	}

	if err := os.Chdir(tmpDir); err != nil {
		return ZON{}, err
	}

	cmd := exec.Command("zig", "init")

	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return ZON{}, fmt.Errorf("zig init: %w", err)
		}

		return ZON{}, fmt.Errorf("zig init: %w: %s", err, msg)
	}

	zonPath := filepath.Join(tmpDir, "build.zig.zon")

	return extractZON(zonPath)
}

func extractZON(zonPath string) (ZON, error) {
	var zon ZON

	f, err := os.Open(zonPath)
	if err != nil {
		return zon, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		text := strings.TrimSpace(scanner.Text())

		if prefix := ".name = "; strings.HasPrefix(text, prefix) {
			zon.name = strings.TrimSuffix(strings.TrimPrefix(text, prefix), ",")
		}

		if prefix := ".fingerprint = "; strings.HasPrefix(text, prefix) {
			fingerprint, _, _ := strings.Cut(strings.TrimPrefix(text, prefix), ",")
			zon.fingerprint = fingerprint
		}
	}

	if err := scanner.Err(); err != nil {
		return zon, err
	}

	if zon.name == "" || zon.fingerprint == "" {
		return zon, fmt.Errorf("extractZON: no name or fingerprint found in %s", zonPath)
	}

	return zon, nil
}
