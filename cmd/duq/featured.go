package main

import (
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

// featured returns the servers shipped with Duq, told first, in their order.
func featured() []manager.Featured {
	return []manager.Featured{
		{Connector: connectors.Connector{Name: "context7", Title: "Context7", URL: "https://mcp.context7.com/mcp", Transport: connectors.StreamableHTTP},
			Description: "Up-to-date documentation and code examples of programming libraries"},
		{Connector: connectors.Connector{Name: "deepwiki", Title: "DeepWiki", URL: "https://mcp.deepwiki.com/mcp", Transport: connectors.StreamableHTTP},
			Description: "Documentation of public GitHub repositories, and questions about them"},
		{Connector: connectors.Connector{Name: "microsoft-learn", Title: "Microsoft Learn", URL: "https://learn.microsoft.com/api/mcp", Transport: connectors.StreamableHTTP},
			Description: "Search and fetch of the official documentation of Microsoft"},
		{Connector: connectors.Connector{Name: "huggingface", Title: "Hugging Face", URL: "https://huggingface.co/mcp", Transport: connectors.StreamableHTTP},
			Description: "Search of the models, datasets, spaces and papers of Hugging Face"},
		{Connector: connectors.Connector{Name: "cloudflare-docs", Title: "Cloudflare Docs", URL: "https://docs.mcp.cloudflare.com/mcp", Transport: connectors.StreamableHTTP},
			Description: "Search of the documentation of Cloudflare"},
		{Connector: connectors.Connector{Name: "gitmcp", Title: "GitMCP", URL: "https://gitmcp.io/docs", Transport: connectors.StreamableHTTP},
			Description: "Documentation of any GitHub repository"},
	}
}
