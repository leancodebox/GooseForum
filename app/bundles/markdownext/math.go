package markdownext

import (
	"bytes"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var kindInlineMath = ast.NewNodeKind("InlineMath")
var kindBlockMath = ast.NewNodeKind("BlockMath")

type inlineMath struct {
	ast.BaseInline
	source string
}

func (*inlineMath) Kind() ast.NodeKind { return kindInlineMath }
func (node *inlineMath) Dump(source []byte, level int) {
	ast.DumpHelper(node, source, level, nil, nil)
}
func (node *inlineMath) Text([]byte) []byte { return []byte(node.source) }

type blockMath struct {
	ast.BaseBlock
	indent int
	closed bool
}

func (*blockMath) Kind() ast.NodeKind { return kindBlockMath }
func (*blockMath) IsRaw() bool        { return true }
func (node *blockMath) Dump(source []byte, level int) {
	ast.DumpHelper(node, source, level, nil, nil)
}

type inlineMathParser struct{}

var mathPriceBeforeFormula = regexp.MustCompile(`^[0-9][0-9.,]*[ \t]+\pL{2}.*\$[A-Za-z\\]$`)

func (inlineMathParser) Trigger() []byte { return []byte{'$'} }
func (inlineMathParser) Parse(_ ast.Node, reader text.Reader, _ parser.Context) ast.Node {
	line, _ := reader.PeekLine()
	if len(line) < 3 || reader.PrecendingCharacter() == '$' || line[1] == '$' || mathSpace(line[1]) {
		return nil
	}
	for end := 1; end < len(line) && line[end] != '\n'; end++ {
		if line[end] == '\\' && end+1 < len(line) && (line[end+1] == '\\' || line[end+1] == '$' || line[end+1] == '`') {
			end++
			continue
		}
		if line[end] == '`' {
			return nil
		}
		if line[end] != '$' {
			continue
		}
		if mathSpace(line[end-1]) || (end+1 < len(line) && (line[end+1] == '$' || line[end+1] >= '0' && line[end+1] <= '9')) {
			return nil
		}
		// A price followed by prose must not consume the opener of a later formula.
		if end+1 < len(line) && mathPriceBeforeFormula.Match(line[1:end+2]) {
			return nil
		}
		reader.Advance(end + 1)
		return &inlineMath{source: string(line[1:end])}
	}
	return nil
}

func mathSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\n' || character == '\r'
}

type blockMathParser struct{}

func (blockMathParser) Trigger() []byte             { return []byte{'$'} }
func (blockMathParser) CanInterruptParagraph() bool { return true }
func (blockMathParser) CanAcceptIndentedLine() bool { return false }
func (blockMathParser) Open(_ ast.Node, reader text.Reader, context parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	if !mathDelimiter(line) || !hasMathClosingLine(reader.Source(), segment) {
		return nil, parser.NoChildren
	}
	return &blockMath{indent: context.BlockOffset()}, parser.NoChildren
}

func (blockMathParser) Continue(block ast.Node, reader text.Reader, _ parser.Context) parser.State {
	node := block.(*blockMath)
	line, segment := reader.PeekLine()
	indent, _ := util.IndentWidth(line, reader.LineOffset())
	if indent < 4 && mathDelimiter(line) {
		node.closed = true
		reader.AdvanceToEOL()
		return parser.Close
	}
	pos, padding := util.IndentPositionPadding(line, reader.LineOffset(), segment.Padding, node.indent)
	if pos >= 0 {
		segment = text.NewSegmentPadding(segment.Start+pos, segment.Stop, padding)
	}
	node.Lines().Append(segment)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (blockMathParser) Close(ast.Node, text.Reader, parser.Context) {}

func mathDelimiter(line []byte) bool { return bytes.Equal(bytes.TrimSpace(line), []byte("$$")) }

func hasMathClosingLine(source []byte, opening text.Segment) bool {
	lineStart := bytes.LastIndexByte(source[:opening.Start], '\n') + 1
	quotes := bytes.Count(source[lineStart:opening.Start], []byte{'>'})
	body := false
	for remaining := source[opening.Stop:]; len(remaining) > 0; {
		line, rest, _ := bytes.Cut(remaining, []byte{'\n'})
		remaining = rest
		for range quotes {
			line = bytes.TrimLeft(line, " \t")
			if len(line) == 0 || line[0] != '>' {
				return false
			}
			line = line[1:]
		}
		if mathDelimiter(line) {
			return body
		}
		body = body || len(bytes.TrimSpace(line)) > 0
	}
	return false
}

type mathRenderer struct{}

func (mathRenderer) RegisterFuncs(register renderer.NodeRendererFuncRegisterer) {
	register.Register(kindInlineMath, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			source := html.EscapeString(node.(*inlineMath).source)
			_, _ = fmt.Fprintf(w, `<span data-math="inline" data-math-source="%s">$%s$</span>`, source, source)
		}
		return ast.WalkContinue, nil
	})
	register.Register(kindBlockMath, func(w util.BufWriter, source []byte, block ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			node := block.(*blockMath)
			value := html.EscapeString(strings.TrimSuffix(string(node.Lines().Value(source)), "\n"))
			if node.closed {
				_, _ = fmt.Fprintf(w, "<div data-math=\"block\" data-math-source=\"%s\">$$\n%s\n$$</div>\n", value, value)
			} else {
				_, _ = fmt.Fprintf(w, "<p>$$\n%s</p>\n", value)
			}
		}
		return ast.WalkContinue, nil
	})
}

type MathExtension struct{}

func (MathExtension) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(parser.WithInlineParsers(util.Prioritized(inlineMathParser{}, 160)))
	md.Parser().AddOptions(parser.WithBlockParsers(util.Prioritized(blockMathParser{}, 710)))
	md.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(mathRenderer{}, 100)))
}
