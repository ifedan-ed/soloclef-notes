package assembly

import (
	"context"
	"fmt"
	"strings"

	"git.danvics.com/danvics/soloclef/soloclef_agent/tool"

	"git.danvics.com/danvics/soloclef/soloclef_assistant/addsources"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/automationdrafts"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/documents"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/figuretool"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/pagereader"
	"git.danvics.com/danvics/soloclef/soloclef_assistant/websearch"
)

// MenuTool is one entry of the composer's tools menu (GET /agent/tools):
// a tool a chat turn of the account is offered, which the person may
// switch off, and on again, for all their messages (Turn.DisabledTools).
type MenuTool struct {
	Name        string
	Description string
	// Group heads the tool's connection in the menu: "Mail", "Google
	// Drive", "Nextcloud", or a connected app's name as the account named
	// it. "" for the chat's own tools.
	Group string
	// Connector is the connection's kind, for its icon: "mail",
	// "google_drive", "nextcloud" or "mcp"; "" with Group.
	Connector string
}

// The connection kinds a menu entry names.
const (
	ConnectorMail      = "mail"
	ConnectorDrive     = "google_drive"
	ConnectorNextcloud = "nextcloud"
	ConnectorApp       = "mcp"
)

// maxMenuDescription bounds one entry's description: the menu shows a
// line, and an app's description is a remote server's text.
const maxMenuDescription = 160

// Menu is the composer's tools menu for one account: the chat's own tools
// this deployment and account have, then the tools of each thing the
// account connected and switched on, in the order Build offers them. It is
// what makes the menu true to what a turn has: a web search is listed when
// its key is connected, the browser when the deployment has one, and a
// mailbox, Drive, Nextcloud or an app exactly when Build would offer its
// tools, so a switch in the menu always reaches a tool that exists.
//
// It reads what Build reads for those tools (a row per kind, and the
// connected apps' definitions, cached across turns by mcptools), and calls
// no app: an app whose tool list was never fetched is fetched as a turn
// would fetch it.
func (a Assembly) Menu(ctx context.Context, userID string) ([]MenuTool, error) {
	menu := make([]MenuTool, 0, len(ownTools))
	seen := map[string]bool{}
	add := func(entry MenuTool) {
		// Build offers one tool per name, the first it meets (an app's tool
		// that takes a name the chat already offers is left out), so the
		// menu lists the same one.
		if seen[entry.Name] {
			return
		}
		seen[entry.Name] = true
		menu = append(menu, entry)
	}
	have, err := a.ownToolsOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, own := range ownTools {
		if have[own.Name] {
			add(MenuTool{Name: own.Name, Description: own.Description})
		}
	}
	for _, kind := range []struct {
		tools            AccountTools
		group, connector string
	}{
		{a.Mail, "Mail", ConnectorMail},
		{a.Drive, "Google Drive", ConnectorDrive},
		{a.Nextcloud, "Nextcloud", ConnectorNextcloud},
	} {
		if kind.tools == nil {
			continue
		}
		connected, err := kind.tools.Connected(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("assembly: reading the account's %s connection: %w", kind.group, err)
		}
		if !connected {
			continue
		}
		for _, t := range kind.tools.ForTurn(userID) {
			add(MenuTool{Name: t.Name, Description: menuDescription(t), Group: kind.group, Connector: kind.connector})
		}
	}
	apps, err := a.Connected.ForTurn(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("assembly: reading the account's connected apps: %w", err)
	}
	// Nothing is connected to by listing; Close only drops the turn's
	// (empty) set of connections.
	defer apps.Close()
	for _, t := range apps.Tools() {
		app, _ := apps.App(t.Name)
		add(MenuTool{Name: t.Name, Description: menuDescription(t), Group: oneLine(app, 60), Connector: ConnectorApp})
	}
	return menu, nil
}

// ownToolsOf names the chat's own tools the account's chat turns can be
// offered: those every deployment has, and those that depend on the
// deployment (the browser, memory, automations, adding sources) or on the
// account (a web search runs on its own key). It asks what Build asks.
func (a Assembly) ownToolsOf(ctx context.Context, userID string) (map[string]bool, error) {
	have := map[string]bool{
		documents.ToolName:        true,
		a.Pages.Name:              true,
		figuretool.ToolName:       true,
		MemoryToolName:            a.Memory != nil,
		addsources.ToolName:       a.Sources != nil,
		automationdrafts.ToolName: a.Automations != nil,
	}
	for _, source := range a.Academic.Tools() {
		have[source.Name] = true
	}
	if a.Browser != nil {
		available, err := a.Browser.Available(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("assembly: reading the account's browser account: %w", err)
		}
		have[pagereader.BrowserToolName] = available
	}
	for _, provider := range []websearch.Provider{websearch.Exa, websearch.Tavily} {
		connected, err := a.Web.Connected(ctx, userID, provider)
		if err != nil {
			return nil, fmt.Errorf("assembly: reading the account's web search connections: %w", err)
		}
		have[provider.ToolName()] = connected
	}
	delete(have, "")
	return have, nil
}

// menuDescription is a tool's description as one menu line: its first
// sentence, or its first clause when that is all there is room for. The
// model's description goes on to say how to call the tool, which is not
// for the person.
func menuDescription(t tool.Tool) string {
	text := strings.Join(strings.Fields(t.Description), " ")
	for _, end := range []string{". ", ": "} {
		if at := strings.Index(text, end); at > 0 {
			text = text[:at]
		}
	}
	text = strings.TrimSuffix(text, ".")
	if text == "" {
		return t.Name
	}
	return oneLine(text, maxMenuDescription)
}
