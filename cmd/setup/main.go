// Prepare a separate, pinned Flutter checkout without overwriting user files.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const rev = "def662ee5b95ce12e98deb19b29f339d474c94b9"

func git(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		log.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}
func mustAbs(path string) string {
	p, err := filepath.Abs(path)
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stat(p); err != nil {
		log.Fatal(err)
	}
	return p
}
func main() {
	patch, err := filepath.Abs("client.patch")
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stat(patch); err != nil {
		log.Fatal("Run from the Wapi project root")
	}
	for _, path := range []string{"contacts.patch", "ui/lib/business_inbox.dart", "ui/lib/wapi_phone_contacts.dart"} {
		if _, err = os.Stat(path); err != nil {
			log.Fatalf("Missing required setup file %s: %v", path, err)
		}
	}
	if err = os.Mkdir("client", 0755); err != nil {
		log.Fatal("Cannot create client directory. Existing files are never overwritten: ", err)
	}
	git("client", "init", "-q")
	git("client", "remote", "add", "origin", "https://github.com/krille-chan/fluffychat.git")
	git("client", "-c", "core.autocrlf=false", "fetch", "--depth=1", "origin", rev)
	git("client", "-c", "core.autocrlf=false", "checkout", "--detach", rev)
	if git("client", "rev-parse", "HEAD") != rev {
		log.Fatal("Unexpected client revision")
	}
	git("client", "-c", "core.autocrlf=false", "apply", "--check", patch)
	git("client", "-c", "core.autocrlf=false", "apply", patch)
	git("client", "-c", "core.autocrlf=false", "apply", "--check", mustAbs("contacts.patch"))
	git("client", "-c", "core.autocrlf=false", "apply", mustAbs("contacts.patch"))
	pubspec, err := os.ReadFile("client/pubspec.yaml")
	if err != nil {
		log.Fatal(err)
	}
	if strings.Count(string(pubspec), "dependencies:\n") < 1 {
		log.Fatal("Cannot locate Flutter dependencies")
	}
	updated := strings.Replace(string(pubspec), "dependencies:\n", "dependencies:\n  flutter_contacts:\n    git:\n      url: https://github.com/QuisApp/flutter_contacts.git\n      ref: 33bcec6c65cce100fd8172d17ee1b1acc39b2164\n", 1)
	if err = os.WriteFile("client/pubspec.yaml", []byte(updated), 0644); err != nil {
		log.Fatal(err)
	}
	contactSource, err := os.ReadFile("ui/lib/wapi_phone_contacts.dart")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile("client/lib/wapi_phone_contacts.dart", contactSource, 0644); err != nil {
		log.Fatal(err)
	}
	widget, err := os.ReadFile("ui/lib/business_inbox.dart")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile("client/lib/business_inbox.dart", widget, 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Wapi Flutter checkout prepared. See README for build steps.")
}
