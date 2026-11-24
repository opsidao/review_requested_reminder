// Command appbundle assembles the macOS .app bundle around an already built
// binary. It is a build tool, used by `make app`.
package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/opsidao/review_requested_reminder/internal/icon"
)

const (
	executable = "review_requested_reminder"
	bundleID   = "com.opsidao.review_requested_reminder"
	appName    = "Review Requested Reminder"
)

func main() {
	binary := flag.String("binary", "bin/"+executable, "path to the built darwin binary")
	out := flag.String("out", "bin/"+appName+".app", "bundle to create (replaced if it exists)")
	version := flag.String("version", "dev", "version string")
	flag.Parse()
	if err := build(*binary, *out, *version); err != nil {
		log.Fatal(err)
	}
	fmt.Println(*out)
}

func build(binary, out, version string) error {
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	contents := filepath.Join(out, "Contents")
	macos := filepath.Join(contents, "MacOS")
	resources := filepath.Join(contents, "Resources")
	for _, d := range []string{macos, resources} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(macos, executable), data, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(infoPlist(version)), 0o644); err != nil {
		return err
	}
	return writeIcns(filepath.Join(resources, "AppIcon.icns"))
}

func writeIcns(path string) error {
	iconset, err := os.MkdirTemp("", "AppIcon-*.iconset")
	if err != nil {
		return err
	}
	defer os.RemoveAll(iconset)
	for _, pt := range []int{16, 32, 128, 256, 512} {
		for _, scale := range []int{1, 2} {
			name := fmt.Sprintf("icon_%dx%d.png", pt, pt)
			if scale == 2 {
				name = fmt.Sprintf("icon_%dx%d@2x.png", pt, pt)
			}
			if err := os.WriteFile(filepath.Join(iconset, name), icon.App(pt*scale), 0o644); err != nil {
				return err
			}
		}
	}
	if out, err := exec.Command("iconutil", "-c", "icns", "-o", path, iconset).CombinedOutput(); err != nil {
		return fmt.Errorf("iconutil: %v: %s", err, out)
	}
	return nil
}

func infoPlist(version string) string {
	var v bytes.Buffer
	_ = xml.EscapeText(&v, []byte(version))
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>%[1]s</string>
  <key>CFBundleDisplayName</key><string>%[1]s</string>
  <key>CFBundleIdentifier</key><string>%[2]s</string>
  <key>CFBundleExecutable</key><string>%[3]s</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>%[4]s</string>
  <key>CFBundleVersion</key><string>%[4]s</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
`, appName, bundleID, executable, v.String())
}
