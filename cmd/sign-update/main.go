// Command sign-update signs the three packages after the release job validates them.
package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"local/phonemic/internal/update"
)

func main() {
	seed, err := base64.StdEncoding.DecodeString(os.Getenv("PHONE_MIC_UPDATE_SEED"))
	os.Unsetenv("PHONE_MIC_UPDATE_SEED")
	version, readErr := os.ReadFile("VERSION")
	if err != nil || readErr != nil || "v"+strings.TrimSpace(string(version)) != os.Getenv("GITHUB_REF_NAME") {
		fmt.Fprintln(os.Stderr, "Missing signing key or incorrect release tag")
		os.Exit(1)
	}
	manifest, err := update.SignedManifest(strings.TrimSpace(string(version)), "dist", seed)
	clear(seed)
	if err != nil || os.WriteFile("dist/"+update.Manifest, manifest, 0644) != nil {
		fmt.Fprintln(os.Stderr, "Could not create a verified update manifest")
		os.Exit(1)
	}
}
