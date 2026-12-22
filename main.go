// Command omnifocus-mcp serves OmniFocus over MCP on stdio.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/gildesmarais/omnifocus-mcp/internal/omni"
	"github.com/gildesmarais/omnifocus-mcp/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version is stamped at release time via -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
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
	if err := server.New(b, version).Run(ctx, &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
