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
func main() {
	patch, err := filepath.Abs("client.patch")
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stat(patch); err != nil {
		log.Fatal("Run from the Wapi project root")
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
	widget, err := os.ReadFile("ui/lib/business_inbox.dart")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile("client/lib/business_inbox.dart", widget, 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Wapi Flutter checkout prepared. See README for build steps.")
}
