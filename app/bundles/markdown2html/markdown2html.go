package markdown2html

import (
	"bytes"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	headingid "github.com/jkboxomine/goldmark-headingid"
	"github.com/leancodebox/GooseForum/app/bundles/markdownext"
	"github.com/leancodebox/GooseForum/app/bundles/outbound"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	nethtml "golang.org/x/net/html"
)

func GetPostVersion() uint32 {
	return 8
}

var md = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
		extension.Typographer,
		markdownext.MathExtension{},
	),
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(), oneboxParser(),
	),
)

var mdExtended = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Typographer, markdownext.Extension{}, markdownext.MathExtension{}), goldmark.WithParserOptions(parser.WithAutoHeadingID(), oneboxParser()))

func ParseExtended(content string) ([]byte, ast.Node) {
	source := []byte(content)
	return source, mdExtended.Parser().Parse(text.NewReader(source))
}

func parsePost(content string, version uint8) ([]byte, ast.Node) {
	if version > 0 {
		return ParseExtended(content)
	}
	return parseMarkdown(content)
}

func PostMarkdownToHTMLVersion(content string, version uint8) string {
	source, doc := parsePost(content, version)
	return renderPost(source, doc, version)
}

func renderPost(source []byte, doc ast.Node, version uint8) string {
	markOneboxParagraphs(source, doc)
	renderer := md
	if version > 0 {
		renderer = mdExtended
	}
	return normalizePostHTML(renderMarkdown(renderer, source, doc))
}

// MarkdownToHTML renders Markdown to HTML with the shared server parser.
func MarkdownToHTML(markdown string) string {
	source, doc := parseMarkdown(markdown)
	return renderMarkdown(md, source, doc)
}

func parseMarkdown(markdown string) ([]byte, ast.Node) {
	source := []byte(markdown)
	ctx := parser.NewContext(parser.WithIDs(headingid.NewIDs()))
	doc := md.Parser().Parse(text.NewReader(source), parser.WithContext(ctx))
	return source, doc
}

func renderMarkdown(renderer goldmark.Markdown, source []byte, doc ast.Node) string {
	var buf bytes.Buffer
	if err := renderer.Renderer().Render(&buf, source, doc); err != nil {
		slog.Error("转化失败", "err", err)
	}
	return buf.String()
}

// PostMarkdownToHTML renders public user content and applies UGC link/image policies.
func PostMarkdownToHTML(markdown string) string {
	return PostMarkdownToHTMLVersion(markdown, 0)
}

// Only Linkify sees bare URLs. Goldmark's other AutoLinks (notably <url>)
// are deliberate links and must never be promoted to previews.
type bareLinkParser struct{ parser.InlineParser }

func oneboxParser() parser.Option {
	return parser.WithInlineParsers(util.Prioritized(bareLinkParser{extension.NewLinkifyParser()}, 998))
}

func (b bareLinkParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.Position()
	n := b.InlineParser.Parse(parent, block, pc)
	if link, ok := n.(*ast.AutoLink); ok && parent.Kind() == ast.KindParagraph && parent.Parent() != nil && parent.Parent().Kind() == ast.KindDocument {
		raw := link.Label(block.Source())
		if bytes.HasPrefix(raw, []byte("https://")) || bytes.HasPrefix(raw, []byte("http://")) {
			link.SetAttributeString("onebox-line", line)
		}
	}
	return n
}

func markOneboxParagraphs(source []byte, doc ast.Node) {
	for p := doc.FirstChild(); p != nil; p = p.NextSibling() {
		if p.Kind() != ast.KindParagraph {
			continue
		}
		for n := p.FirstChild(); n != nil; n = n.NextSibling() {
			link, ok := n.(*ast.AutoLink)
			if !ok {
				continue
			}
			index, bare := link.AttributeString("onebox-line")
			if !bare {
				continue
			}
			line := p.Lines().At(index.(int))
			mode := "inline"
			if bytes.Equal(bytes.TrimSpace(line.Value(source)), link.Label(source)) {
				mode = "card"
			}
			p.SetAttributeString("data-onebox", "1")
			link.SetAttributeString("data-onebox-mode", mode)
		}
	}
}

// ContentAnalysis contains values derived from one Markdown parse.
type ContentAnalysis struct {
	RenderedHTML  string
	Description   string
	PlainText     string `json:"-"`
	ImageURLs     []string
	FirstImageURL string
}

// AnalyzeContent extracts topic metadata without rendering HTML.
func AnalyzeContent(content string, maxDescriptionLength int) ContentAnalysis {
	return AnalyzeContentVersion(content, maxDescriptionLength, 0)
}

func AnalyzeContentVersion(content string, maxDescriptionLength int, version uint8) ContentAnalysis {
	return AnalyzeTopicContentVersion(content, maxDescriptionLength, version, false)
}

// AnalyzeTopicContentVersion reuses one AST for metadata and optional rendered HTML.
func AnalyzeTopicContentVersion(content string, maxDescriptionLength int, version uint8, render bool) ContentAnalysis {
	source, doc := parsePost(content, version)
	imageURLs := extractImageURLs(doc)
	result := ContentAnalysis{ImageURLs: imageURLs}
	if len(imageURLs) > 0 {
		result.FirstImageURL = imageURLs[0]
	}
	if maxDescriptionLength > 0 {
		result.PlainText = descriptionText(source, doc)
		result.Description = truncateDescription(result.PlainText, maxDescriptionLength)
	}
	if render {
		result.RenderedHTML = renderPost(source, doc, version)
	}
	return result
}

// AnalyzePostContent renders a post and extracts its file references from the same AST.
func AnalyzePostContent(content string) ContentAnalysis {
	return AnalyzePostContentVersion(content, 0)
}

func AnalyzePostContentVersion(content string, version uint8) ContentAnalysis {
	return AnalyzeTopicContentVersion(content, 0, version, true)
}

func normalizePostHTML(raw string) string {
	// Goldmark already emitted a complete paragraph. Only plain text that
	// survives HTML parsing and escaping byte-for-byte can skip the DOM pass.
	if body, ok := strings.CutPrefix(raw, "<p>"); ok {
		if text, ok := strings.CutSuffix(body, "</p>\n"); ok && !strings.ContainsAny(text, "<>&'\"\r\x00") {
			return raw
		}
	}
	return normalizePostDOM(raw)
}

func normalizePostDOM(raw string) string {
	root, err := nethtml.Parse(strings.NewReader("<div>" + raw + "</div>"))
	if err != nil {
		return raw
	}

	var walk func(*nethtml.Node)
	walk = func(node *nethtml.Node) {
		if node.Type == nethtml.ElementNode {
			switch node.Data {
			case "a":
				if isExternalHTTPLink(getHTMLAttr(node, "href")) {
					setHTMLAttr(node, "href", outbound.Link(getHTMLAttr(node, "href")))
					setHTMLAttr(node, "target", "_blank")
					setHTMLAttr(node, "rel", "nofollow ugc noopener noreferrer")
				}
			case "img":
				setHTMLAttr(node, "loading", "lazy")
				setHTMLAttr(node, "decoding", "async")
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)

	container := findFirstElement(root, "div")
	if container == nil {
		return raw
	}
	var buf bytes.Buffer
	for child := container.FirstChild; child != nil; child = child.NextSibling {
		if err := nethtml.Render(&buf, child); err != nil {
			return raw
		}
	}
	return buf.String()
}

func getHTMLAttr(node *nethtml.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func isExternalHTTPLink(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && ((parsed.IsAbs() && (parsed.Scheme == "http" || parsed.Scheme == "https")) || strings.HasPrefix(value, "//"))
}

func findFirstElement(node *nethtml.Node, tag string) *nethtml.Node {
	if node == nil {
		return nil
	}
	if node.Type == nethtml.ElementNode && node.Data == tag {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findFirstElement(child, tag); found != nil {
			return found
		}
	}
	return nil
}

func setHTMLAttr(node *nethtml.Node, key, value string) {
	for i := range node.Attr {
		if node.Attr[i].Key == key {
			node.Attr[i].Val = value
			return
		}
	}
	node.Attr = append(node.Attr, nethtml.Attribute{Key: key, Val: value})
}

// GetParser returns the shared goldmark parser.
func GetParser() goldmark.Markdown {
	return md
}

// ExtractFirstImageURL returns the first public image destination from Markdown.
func ExtractFirstImageURL(content string) string {
	return ExtractFirstImageURLVersion(content, 0)
}

func ExtractFirstImageURLVersion(content string, version uint8) string {
	urls := ExtractImageURLsVersion(content, version)
	if len(urls) == 0 {
		return ""
	}
	return urls[0]
}

func ExtractImageURLs(content string) []string {
	return ExtractImageURLsVersion(content, 0)
}

func ExtractImageURLsVersion(content string, version uint8) []string {
	_, doc := parsePost(content, version)
	return extractImageURLs(doc)
}

func extractImageURLs(doc ast.Node) []string {
	imageURLs := make([]string, 0)
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		image, ok := n.(*ast.Image)
		if !ok {
			return ast.WalkContinue, nil
		}
		imageURL := strings.TrimSpace(string(image.Destination))
		if isPublicImageURL(imageURL) {
			imageURLs = append(imageURLs, imageURL)
		}
		return ast.WalkContinue, nil
	})
	return imageURLs
}

func isPublicImageURL(value string) bool {
	if value == "" || strings.HasPrefix(value, "data:") || strings.HasPrefix(value, "blob:") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	if parsed.IsAbs() {
		return parsed.Scheme == "http" || parsed.Scheme == "https"
	}
	return strings.HasPrefix(value, "/")
}

// ExtractDescription extracts readable summary text from Markdown.
func ExtractDescription(content string, maxLength int) string {
	return ExtractDescriptionVersion(content, maxLength, 0)
}

func ExtractDescriptionVersion(content string, maxLength int, version uint8) string {
	if maxLength <= 0 {
		maxLength = 200
	}
	source, doc := parsePost(content, version)
	return truncateDescription(descriptionText(source, doc), maxLength)
}

func descriptionText(source []byte, doc ast.Node) string {
	var textParts []string
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch node := n.(type) {
			case *ast.Heading, *ast.Paragraph, *ast.ListItem:
				textContent := extractDescriptionBlockText(node, source)
				if textContent != "" && utf8.RuneCountInString(textContent) > 3 {
					textParts = append(textParts, textContent)
				}
				return ast.WalkSkipChildren, nil
			case *ast.CodeBlock, *ast.FencedCodeBlock:
				return ast.WalkSkipChildren, nil
			case *ast.Image:
				return ast.WalkSkipChildren, nil
			}
		}
		return ast.WalkContinue, nil
	})

	if err != nil {
		return fallbackExtractDescription(string(source), len(source))
	}

	description := strings.Join(textParts, " ")
	description = strings.ReplaceAll(description, "\n", " ")
	description = strings.ReplaceAll(description, "\t", " ")
	for strings.Contains(description, "  ") {
		description = strings.ReplaceAll(description, "  ", " ")
	}
	return strings.TrimSpace(description)
}

func truncateDescription(description string, maxLength int) string {
	for i := range description {
		if maxLength == 0 {
			return description[:i] + "..."
		}
		maxLength--
	}
	return description
}

// ExtractPreview converts Markdown into compact readable text for notifications and activity lists.
func ExtractPreview(content string, maxLength int) string {
	return ExtractPreviewVersion(content, maxLength, 0)
}

func ExtractPreviewVersion(content string, maxLength int, version uint8) string {
	if maxLength <= 0 {
		return ""
	}

	source, doc := parsePost(content, version)
	var builder strings.Builder
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *markdownext.Node:
			builder.Write(node.Text(source))
		case *ast.Text:
			builder.Write(node.Segment.Value(source))
			if node.SoftLineBreak() || node.HardLineBreak() {
				builder.WriteByte(' ')
			}
		case *ast.Image:
			builder.WriteString("[图片]")
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Paragraph, *ast.Heading, *ast.ListItem:
			if builder.Len() > 0 {
				builder.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})

	// Stop normalizing once the requested prefix is complete. Do not
	// retain the entire post through a substring of a large field.
	var preview strings.Builder
	for field := range strings.FieldsSeq(builder.String()) {
		if preview.Len() > 0 {
			if maxLength == 0 {
				return string([]rune(preview.String()))
			}
			preview.WriteByte(' ')
			maxLength--
		}
		for i := range field {
			if maxLength == 0 {
				preview.WriteString(field[:i])
				// As before, only truncated previews replace invalid UTF-8.
				return string([]rune(preview.String()))
			}
			maxLength--
		}
		preview.WriteString(field)
	}
	return preview.String()
}

func extractDescriptionBlockText(node ast.Node, source []byte) string {
	var builder strings.Builder
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch typed := n.(type) {
		case *markdownext.Node:
			builder.Write(typed.Text(source))
		case *ast.Text:
			builder.Write(typed.Segment.Value(source))
			if typed.SoftLineBreak() || typed.HardLineBreak() {
				builder.WriteByte(' ')
			}
		case *ast.CodeBlock, *ast.FencedCodeBlock, *ast.Image:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})

	textContent := strings.ReplaceAll(builder.String(), "\n", " ")
	textContent = strings.ReplaceAll(textContent, "\t", " ")
	for strings.Contains(textContent, "  ") {
		textContent = strings.ReplaceAll(textContent, "  ", " ")
	}
	return strings.TrimSpace(textContent)
}

// fallbackExtractDescription strips common Markdown markers without parsing.
func fallbackExtractDescription(content string, maxLength int) string {
	lines := strings.Split(content, "\n")
	var textLines []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "```") {
			continue
		}

		if strings.Contains(line, "![]") || (strings.Contains(line, "![") && strings.Contains(line, "](") && strings.Contains(line, ")")) {
			continue
		}

		if strings.HasPrefix(line, "#") {
			line = strings.TrimLeft(line, "# ")
		}

		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
			line = line[2:]
		}

		if len(line) > 10 {
			textLines = append(textLines, line)
		}
	}

	description := strings.Join(textLines, " ")

	if utf8.RuneCountInString(description) > maxLength {
		runes := []rune(description)
		if len(runes) > maxLength {
			description = string(runes[:maxLength]) + "..."
		}
	}

	return description
}

// ExtractSearchContent extracts searchable text while preserving useful Markdown context.
func ExtractSearchContent(content string) string {
	reader := text.NewReader([]byte(content))
	doc := GetParser().Parser().Parse(reader)

	var searchBuf strings.Builder
	stack := make([]ast.Node, 0, 8)

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if n.Kind() == ast.KindHeading || n.Kind() == ast.KindThematicBreak {
				if searchBuf.Len() > 0 {
					searchBuf.WriteByte('\n')
				}
			}
			stack = append(stack, n)
		} else {
			stack = stack[:len(stack)-1]
		}

		switch node := n.(type) {
		case *ast.Text:
			if entering {
				if searchBuf.Len() > 0 && shouldInsertSpace(stack) {
					searchBuf.WriteByte(' ')
				}
				segment := node.Segment
				searchBuf.Write(segment.Value(reader.Source()))
			}

		case *ast.Link:
			if entering {
				searchBuf.WriteString("[")
			} else {
				dest := node.Destination
				searchBuf.WriteString("](")
				searchBuf.Write(dest)
				searchBuf.WriteString(")")
			}

		case *ast.CodeSpan:
			searchBuf.WriteString("`")

		case *ast.Image:
			if entering {
				searchBuf.WriteString("![")
			} else {
				dest := node.Destination
				searchBuf.WriteString("](")
				searchBuf.Write(dest)
				searchBuf.WriteString(")")
			}

		case *ast.CodeBlock, *ast.FencedCodeBlock:
			return ast.WalkSkipChildren, nil

		case *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	return compactWhitespace(searchBuf.String())
}

// shouldInsertSpace decides whether adjacent text nodes need a separator.
func shouldInsertSpace(stack []ast.Node) bool {
	if len(stack) == 0 {
		return false
	}

	for _, s := range slices.Backward(stack) {
		switch s.Kind() {
		case ast.KindParagraph:
			return true
		case ast.KindHeading:
			return true
		}
	}
	return false
}

// compactWhitespace collapses repeated whitespace while preserving paragraph breaks.
func compactWhitespace(s string) string {
	var buf strings.Builder
	lines := strings.Split(s, "\n")

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(trimmed)

		if i < len(lines)-1 && strings.HasPrefix(trimmed, "#") {
			buf.WriteByte('\n')
		}
	}
	return buf.String()
}
