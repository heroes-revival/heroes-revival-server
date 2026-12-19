package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"revival/internal/config"
)

// prepareApp makes the game app for the phone with the patcher, the first
// time and whenever the address or the patcher changes. It returns a line for the start-up
// summary; it never stops the server.
func prepareApp(cfg *config.Config, home, gameFiles string) string {
	if !cfg.App.Make {
		return ""
	}
	out := filepath.Join(home, "app", "heroes-revival.apk")
	stamp := filepath.Join(home, "app", "address.txt")
	address := cfg.App.Address
	if address == "" {
		if cfg.Server.Address == "127.0.0.1" {
			return "not made: server.address is 127.0.0.1, so no phone or emulator could reach it"
		}
		ips := lanAddresses()
		switch len(ips) {
		case 0:
			return "not made: this computer has no network address (connect it to your Wi-Fi first)"
		case 1:
			address = "http://" + ips[0] + ":" + strconv.Itoa(cfg.Server.Port)
		default:
			return fmt.Sprintf("not made: this computer has several network addresses (%s); choose one in app.address",
				strings.Join(ips, ", "))
		}
	}
	patcher := filepath.Join(home, "patch")
	if runtime.GOOS == "windows" {
		patcher += ".exe"
	}
	version := patcherVersion(patcher, gameFiles)
	if old, err := os.ReadFile(stamp); err == nil {
		madeFor, madeBy, _ := strings.Cut(strings.TrimSpace(string(old)), "\n")
		if _, err := os.Stat(out); err == nil && madeFor == address && (version == "" || madeBy == version) {
			return fmt.Sprintf("%s (talks to %s)", out, address)
		}
	}
	if version == "" {
		return "not made: put the patcher (" + filepath.Base(patcher) + " and its rules folder) next to play"
	}
	apps, _ := filepath.Glob(filepath.Join(gameFiles, "client", "*.apk"))
	if len(apps) != 1 {
		return "not made: game-files/client needs your copy of the game (one .apk file)"
	}
	cmd := exec.Command(patcher, "-out", out, apps[0], address)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Run(); err != nil {
		lines := strings.Split(strings.TrimSpace(log.String()), "\n")
		return "not made: " + strings.TrimSpace(lines[len(lines)-1])
	}
	if err := os.WriteFile(stamp, []byte(address+"\n"+version+"\n"), 0o644); err != nil {
		return "made, but its address could not be noted: " + err.Error()
	}
	return fmt.Sprintf("%s (new, talks to %s; install this file; if the phone refuses, uninstall the game first)", out, address)
}

// patcherVersion is a fingerprint of the patcher, its rules and the
// player's own files it would put in the app, so the app is made again when one changes. It is empty when there is no patcher.
func patcherVersion(patcher, gameFiles string) string {
	sum := sha256.New()
	rules := filepath.Join(filepath.Dir(patcher), "rules", "known-builds.json")
	scenes, _ := filepath.Glob(filepath.Join(gameFiles, "client", "scenes", "*.zip"))
	others, _ := filepath.Glob(filepath.Join(gameFiles, "client", "assets", "*"))
	for _, name := range slices.Concat([]string{patcher, rules}, scenes, others) {
		data, err := os.ReadFile(name)
		if err != nil {
			return ""
		}
		sum.Write(data)
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}
