package cmd

import "github.com/spf13/cobra"

// RootCmd is the plain cobra container. All browser handling lives in the
// agent daemon and the desktop package; the CLI only dispatches subcommands.
var RootCmd = &cobra.Command{
	Use:   "roderik",
	Short: "Browser automation CLI with agent-client/daemon and split MCP modes",
	Long: `Roderik drives Chrome through the DevTools protocol.

1) Agent workflow (recommended): use "agent-client" to send commands to an
   "agent-daemon" session (headless Linux or desktop-attached Windows Chrome).
2) MCP workflow: run a dedicated single-backend MCP server:
   - "mcp-headless" for Linux/headless automation
   - "mcp-desktop" for Windows interactive Chrome
   - compatibility "mcp" starts the headless server`,
	Example: `  # Recommended: agent-client workflow
  roderik agent-client open https://example.com
  roderik agent-client snapshot -i
  roderik agent-client click @e1

  # Client-only utilities (no browser session required)
  roderik duck golang mcp
  roderik yttrans https://youtu.be/abcdefghijk

  # MCP servers
  roderik mcp-headless
  roderik.exe mcp-desktop`,
}
