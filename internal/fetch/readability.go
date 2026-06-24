package fetch

import (
	"bytes"
	"net/url"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"golang.org/x/net/html"
)

// ToMarkdown extracts the main readable content of an HTML page and renders it
// as markdown. On a failed/empty extraction it falls back to the page title and
// meta description so the model gets *something* instead of guessing further.
func ToMarkdown(htmlBytes []byte, pageURL string, maxLen int) string {
	u, _ := url.Parse(pageURL)

	metaTitle, metaDesc := extractMeta(htmlBytes)

	title := metaTitle
	var body string

	article, err := readability.FromReader(bytes.NewReader(htmlBytes), u)
	if err == nil && article.Node != nil {
		if t := strings.TrimSpace(article.Title()); t != "" {
			title = t
		}
		if md, cErr := htmltomarkdown.ConvertNode(article.Node); cErr == nil {
			body = strings.TrimSpace(string(md))
		}
		if body == "" {
			if ex := strings.TrimSpace(article.Excerpt()); ex != "" {
				body = ex
			}
		}
	}

	// Fallback: nothing readable was extracted (JS-heavy / protected page).
	if body == "" {
		if metaDesc != "" {
			body = metaDesc
		} else {
			body = "_No readable content could be extracted from this page (it may be " +
				"JavaScript-rendered or access-protected)._"
		}
	}

	header := make([]string, 0, 2)
	if title != "" {
		header = append(header, "# "+title)
	}
	if pageURL != "" {
		header = append(header, "Source: "+pageURL)
	}

	out := body
	if len(header) > 0 {
		out = strings.Join(header, "\n") + "\n\n" + body
	}
	return truncateByParagraphs(out, maxLen)
}

// extractMeta pulls <title> and the meta description (name=description or
// og:description) for the fallback path.
func extractMeta(htmlBytes []byte) (title, desc string) {
	doc, err := html.Parse(bytes.NewReader(htmlBytes))
	if err != nil {
		return "", ""
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if title == "" && n.FirstChild != nil {
					title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "meta":
				var name, prop, content string
				for _, a := range n.Attr {
					switch strings.ToLower(a.Key) {
					case "name":
						name = strings.ToLower(a.Val)
					case "property":
						prop = strings.ToLower(a.Val)
					case "content":
						content = a.Val
					}
				}
				if desc == "" && (name == "description" || prop == "og:description") {
					desc = strings.TrimSpace(content)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return title, desc
}

func truncateByParagraphs(text string, maxLen int) string {
	if maxLen <= 0 || len(text) <= maxLen {
		return text
	}
	const mark = "\n\n[…truncated]"
	budget := maxLen - len(mark)
	if budget < 0 {
		budget = maxLen
	}
	cut := strings.LastIndex(text[:budget], "\n\n")
	var head string
	if cut > 0 {
		head = text[:cut]
	} else {
		head = text[:budget]
	}
	return head + mark
}
