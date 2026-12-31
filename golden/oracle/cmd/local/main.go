// local is the loopback HTTP entry point of the v4.y engine.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/gateway/local"
	"github.com/babyname/fate/v4/golden/oracle/gateway/sdk"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "loopback address")
	assetPath := flag.String("asset", "golden/oracle/testdata/lexicon-golden.json", "lexicon asset path")
	manifestPath := flag.String("manifest", "golden/oracle/testdata/MANIFEST.json", "manifest path")
	versionFile := flag.String("version-file", "VERSION", "version file")
	lookupBase := flag.String("lookup-base", "", "official lookup entry base URL")
	flag.Parse()

	raw, err := os.ReadFile(*versionFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	view, gate, err := asset.Open(*assetPath, *manifestPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !gate.Passes {
		fmt.Fprintln(os.Stderr, "asset gate failed:", gate.Violations)
		os.Exit(1)
	}
	engine, err := sdk.NewDefaultEngine(view)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	srv, err := local.NewServer(engine, local.Config{
		ProgramVersion: strings.TrimSpace(string(raw)),
		LookupBaseURL:  *lookupBase,
		Clock:          func() int64 { return time.Now().Unix() },
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "serving on http://%s\n", *addr)
	if err := srv.ListenAndServe(*addr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
