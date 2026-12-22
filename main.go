// Command omnifocus-mcp serves OmniFocus over MCP on stdio.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/gildesmarais/omnifocus-mcp/internal/omni"
	"github.com/gildesmarais/omnifocus-mcp/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version is stamped at release time via -ldflags "-X main.version=…".
var version = "dev"

// resolveVersion prefers the stamped version; an unstamped build (go install
// …@v0.2.0) falls back to the module version recorded in the build info.
func resolveVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(resolveVersion())
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	read, write, err := omni.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	b := omni.New()
	b.Timeout, b.WriteTimeout = read, write
	if err := server.New(b, resolveVersion()).Run(ctx, &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
