// assetctl validates a versioned lexicon asset against its manifest.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/babyname/fate/v4/asset"
)

func main() {
	assetPath := flag.String("asset", "", "path to the lexicon asset JSON")
	manifestPath := flag.String("manifest", "", "path to the manifest JSON")
	gate := flag.Bool("gate", false, "exit non-zero when the report does not pass")
	flag.Parse()

	if *assetPath == "" || *manifestPath == "" {
		fmt.Fprintln(os.Stderr, "usage: assetctl -asset <file> -manifest <file> [-gate]")
		os.Exit(2)
	}
	m, err := asset.LoadManifest(*manifestPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	data, err := os.ReadFile(*assetPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	rep, err := asset.Validate(data, m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	out, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(out))
	if *gate && !rep.Passes {
		os.Exit(1)
	}
}
