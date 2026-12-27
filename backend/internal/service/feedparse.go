package service

import (
	"bytes"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html/charset"
)

// parseFeedXML 先严格解析，失败后再尝试修复常见的 XML 语法问题。
// 返回的 repaired 表示是否经过了修复流程才解析成功。
func parseFeedXML(body []byte) (*gofeed.Feed, bool, error) {
	parser := gofeed.NewParser()
	feed, err := parser.ParseString(string(body))
	if err == nil {
		return feed, false, nil
	}
	originalErr := err

	clean := normalizeFeedText(body)
	restored := repairEntities(clean)
	candidates := []string{restored, repairXMLStructure(restored)}
	seen := map[string]bool{string(body): true}
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		repaired, rerr := parser.ParseString(candidate)
		if rerr == nil {
			return repaired, true, nil
		}
	}
	return nil, false, originalErr
}

var (
	xmlDeclPattern = regexp.MustCompile(`(?is)<\?xml[\s\S]*?\?>`)
	declEncodingRe = regexp.MustCompile(`(?i)\bencoding\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	feedRootRe     = regexp.MustCompile(`(?is)<(?:rss|feed|rdf(?::rdf)?)[\s/>]`)
)

// normalizeFeedText 统一转成 UTF-8，去掉 BOM、前导垃圾、非法字符和非法 UTF-8 字节，
// 并把 XML 声明里的 encoding 改为 UTF-8，方便后续按字节修复。
func normalizeFeedText(body []byte) string {
	raw := bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})

	label := ""
	switch {
	case bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		label = "utf-16be"
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}):
		label = "utf-16le"
	default:
		if m := xmlDeclPattern.Find(raw); m != nil {
			if em := declEncodingRe.FindSubmatch(m); em != nil {
				label = string(em[1])
				if label == "" {
					label = string(em[2])
				}
			}
		}
	}

	text := raw
	if label != "" && !isUTF8Label(label) {
		if r, err := charset.NewReaderLabel(label, bytes.NewReader(raw)); err == nil {
			if decoded, err := io.ReadAll(r); err == nil {
				text = decoded
			}
		}
	}

	s := strings.ToValidUTF8(string(text), "\uFFFD")
	s = strings.TrimPrefix(s, "\uFEFF")
	s = strings.TrimLeft(s, " \t\r\n")

	// 非法 XML 1.0 字符（控制字符等）会让 encoding/xml 直接报错，需要剔除
	var clean strings.Builder
	clean.Grow(len(s))
	for _, r := range s {
		if isXMLChar(r) {
			clean.WriteRune(r)
		}
	}
	s = clean.String()

	// 去掉根元素或 XML 声明之前的多余内容，避免 “junk before XML” 类错误
	start := len(s)
	if loc := xmlDeclPattern.FindStringIndex(s); loc != nil && loc[0] < start {
		start = loc[0]
	}
	if loc := feedRootRe.FindStringIndex(s); loc != nil && loc[0] < start {
		start = loc[0]
	}
	if start < len(s) && start > 0 {
		s = s[start:]
	}

	// 已经按声明转成 UTF-8，声明里的 encoding 必须同步改掉，否则 gofeed 会二次转码
	if strings.HasPrefix(strings.ToLower(s), "<?xml") {
		if end := strings.Index(s, "?>"); end > 0 {
			decl := declEncodingRe.ReplaceAllString(s[:end], `encoding="UTF-8"`)
			s = decl + s[end:]
		}
	}
	return s
}

func isUTF8Label(label string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		return true
	}
	return false
}

// repairEntities 转义非法的裸 &、把未定义的 HTML 命名实体转成数字字符引用，
// 跳过 CDATA、注释与 DOCTYPE，避免破坏其中的原始内容。
func repairEntities(s string) string {
	var b strings.Builder
	b.Grow(len(s) + len(s)/16 + 16)
	for i := 0; i < len(s); {
		if s[i] == '<' {
			switch {
			case strings.HasPrefix(s[i:], "<!--"):
				if end := strings.Index(s[i+4:], "-->"); end >= 0 {
					end = i + 4 + end + 3
					b.WriteString(s[i:end])
					i = end
					continue
				}
				b.WriteString(s[i:])
				i = len(s)
				continue
			case strings.HasPrefix(s[i:], "<![CDATA["):
				if end := strings.Index(s[i+9:], "]]>"); end >= 0 {
					end = i + 9 + end + 3
					b.WriteString(s[i:end])
					i = end
					continue
				}
				b.WriteString(s[i:])
				i = len(s)
				continue
			case hasPrefixFold(s[i:], "<!DOCTYPE"):
				if end := findDeclarationEnd(s, i); end > i {
					b.WriteString(s[i:end])
					i = end
					continue
				}
			}
		}
		if s[i] != '&' {
			b.WriteByte(s[i])
			i++
			continue
		}
		repl, consumed := repairEntityAt(s, i)
		b.WriteString(repl)
		i += consumed
	}
	return b.String()
}

// repairEntityAt 检查位置 i 处的 &：合法实体原样保留，HTML 命名实体转数字引用，
// 其余裸 & 转义为 &amp;。
func repairEntityAt(s string, i int) (string, int) {
	n := len(s)
	if i+1 >= n {
		return "&amp;", 1
	}
	if s[i+1] == '#' {
		k := i + 2
		base := 10
		if k < n && (s[k] == 'x' || s[k] == 'X') {
			base = 16
			k++
		}
		digitsStart := k
		for k < n && isDigitForBase(s[k], base) {
			k++
		}
		if k == digitsStart {
			return "&amp;", 1
		}
		digits := s[digitsStart:k]
		consumed := k - i
		hasSemi := k < n && s[k] == ';'
		if hasSemi {
			consumed++
		}
		value, err := strconv.ParseInt(digits, base, 32)
		if err != nil || value < 0 || value > 0x10FFFF || !isXMLChar(rune(value)) {
			return "&#xFFFD;", consumed
		}
		if hasSemi {
			return s[i : k+1], consumed
		}
		return "&#" + digits + ";", consumed
	}

	k := i + 1
	for k < n && isASCIIAlnum(s[k]) {
		k++
	}
	if k == i+1 {
		return "&amp;", 1
	}
	name := s[i+1 : k]
	hasSemi := k < n && s[k] == ';'
	boundary := k == n || (!isASCIIAlnum(s[k]) && s[k] != '=')
	if isXMLPredefinedEntity(name) {
		if hasSemi {
			return s[i : k+1], k + 1 - i
		}
		if boundary {
			return "&" + name + ";", k - i
		}
		return "&amp;", 1
	}
	if hasSemi {
		if repl, ok := decodeHTMLEntity(name); ok {
			return repl, k + 1 - i
		}
		return "&amp;", 1
	}
	if boundary {
		if repl, ok := decodeHTMLEntity(name); ok {
			return repl, k - i
		}
	}
	return "&amp;", 1
}

func decodeHTMLEntity(name string) (string, bool) {
	raw := "&" + name + ";"
	decoded := html.UnescapeString(raw)
	if decoded == raw || decoded == "" {
		return "", false
	}
	var b strings.Builder
	for _, r := range decoded {
		if !isXMLChar(r) {
			r = '\uFFFD'
		}
		b.WriteString("&#x")
		b.WriteString(strconv.FormatInt(int64(r), 16))
		b.WriteByte(';')
	}
	return b.String(), true
}

func isXMLPredefinedEntity(name string) bool {
	switch name {
	case "amp", "lt", "gt", "quot", "apos":
		return true
	}
	return false
}

// repairXMLStructure 修复未闭合/错配的标签、孤立结束标签、未加引号或缺少值的属性，
// 同时把 ISO-8859 之外常见的内嵌 HTML 空标签（br、img 等）补成自闭合。
func repairXMLStructure(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 32)
	stack := make([]string, 0, 16)
	for i := 0; i < len(s); {
		if s[i] != '<' {
			next := strings.IndexByte(s[i:], '<')
			if next < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString(s[i : i+next])
			i += next
			continue
		}

		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			if end := strings.Index(rest[4:], "-->"); end < 0 {
				b.WriteString(rest)
				b.WriteString("-->")
				i = len(s)
			} else {
				end = i + 4 + end + 3
				b.WriteString(s[i:end])
				i = end
			}
			continue
		case strings.HasPrefix(rest, "<![CDATA["):
			if end := strings.Index(rest[9:], "]]>"); end < 0 {
				// 未闭合的 CDATA：在下一个结束标签前补上 ]]>，把后面的结构留给正常解析
				tail := rest[9:]
				if cut := strings.Index(tail, "</"); cut >= 0 {
					b.WriteString(rest[:9+cut])
					b.WriteString("]]>")
					i += 9 + cut
				} else {
					b.WriteString(rest)
					b.WriteString("]]>")
					i = len(s)
				}
			} else {
				end = i + 9 + end + 3
				b.WriteString(s[i:end])
				i = end
			}
			continue
		case strings.HasPrefix(rest, "<?"):
			if end := strings.Index(rest[2:], "?>"); end < 0 {
				b.WriteString(rest)
				b.WriteString("?>")
				i = len(s)
			} else {
				end = i + 2 + end + 2
				b.WriteString(s[i:end])
				i = end
			}
			continue
		case strings.HasPrefix(rest, "<!"):
			if end := findDeclarationEnd(s, i); end > i {
				b.WriteString(s[i:end])
				i = end
			} else {
				b.WriteString(rest)
				i = len(s)
			}
			continue
		case strings.HasPrefix(rest, "</"):
			end := findTagEnd(s, i)
			if end < 0 {
				i = len(s)
				continue
			}
			name, ok := parseLeadingName(s[i+2 : end])
			if !ok {
				i = end + 1
				continue
			}
			idx := findOpenTag(stack, name)
			if idx >= 0 {
				for len(stack) > idx+1 {
					b.WriteString("</")
					b.WriteString(stack[len(stack)-1])
					b.WriteString(">")
					stack = stack[:len(stack)-1]
				}
				b.WriteString("</")
				b.WriteString(stack[idx])
				b.WriteString(">")
				stack = stack[:idx]
			}
			i = end + 1
			continue
		default:
			rawName, ok := parseLeadingName(s[i+1:])
			if !ok {
				b.WriteString("&lt;")
				i++
				continue
			}
			end := findTagEnd(s, i)
			if end < 0 {
				i = len(s)
				continue
			}
			raw := s[i : end+1]
			rebuilt, selfClosing, ok := rewriteStartTag(raw, rawName)
			if !ok {
				b.WriteString(raw)
				i = end + 1
				continue
			}
			if isHTMLVoidTag(rawName) && !selfClosing {
				rebuilt = strings.TrimSuffix(rebuilt, ">") + "/>"
				selfClosing = true
			}
			b.WriteString(rebuilt)
			if !selfClosing {
				stack = append(stack, rawName)
			}
			i = end + 1
			continue
		}
	}

	for k := len(stack) - 1; k >= 0; k-- {
		b.WriteString("</")
		b.WriteString(stack[k])
		b.WriteString(">")
	}
	return b.String()
}

// rewriteStartTag 重新规范化开始标签中的属性，给未加引号的值补上引号。
func rewriteStartTag(raw, name string) (string, bool, bool) {
	if len(raw) < len(name)+2 {
		return "", false, false
	}
	body := raw[1+len(name) : len(raw)-1]

	var attrs []string
	seen := make(map[string]bool)
	selfClosing := false
	for i := 0; i < len(body); {
		for i < len(body) && isXMLSpace(body[i]) {
			i++
		}
		if i >= len(body) {
			break
		}
		if body[i] == '/' {
			j := i + 1
			for j < len(body) && isXMLSpace(body[j]) {
				j++
			}
			if j == len(body) {
				selfClosing = true
				i = j
				break
			}
			i++
			continue
		}
		if body[i] == '=' || body[i] == '"' || body[i] == '\'' || body[i] == '<' {
			return "", false, false
		}
		start := i
		for i < len(body) && !isXMLSpace(body[i]) && body[i] != '=' {
			if body[i] == '"' || body[i] == '\'' || body[i] == '<' || body[i] == '>' {
				return "", false, false
			}
			i++
		}
		attrName := body[start:i]
		if !isValidXMLName(attrName) {
			return "", false, false
		}

		j := i
		for j < len(body) && isXMLSpace(body[j]) {
			j++
		}
		value := "true"
		if j < len(body) && body[j] == '=' {
			i = j + 1
			for i < len(body) && isXMLSpace(body[i]) {
				i++
			}
			if i < len(body) && (body[i] == '"' || body[i] == '\'') {
				quote := body[i]
				i++
				vstart := i
				for i < len(body) && body[i] != quote {
					i++
				}
				value = body[vstart:i]
				if i < len(body) {
					i++
				}
			} else {
				vstart := i
				for i < len(body) && !isXMLSpace(body[i]) {
					i++
				}
				value = body[vstart:i]
			}
		}
		if seen[attrName] {
			continue
		}
		seen[attrName] = true
		attrs = append(attrs, attrName+`="`+escapeAttrValue(value)+`"`)
	}

	var b strings.Builder
	b.WriteByte('<')
	b.WriteString(name)
	for _, attr := range attrs {
		b.WriteByte(' ')
		b.WriteString(attr)
	}
	if selfClosing {
		b.WriteString("/>")
	} else {
		b.WriteByte('>')
	}
	return b.String(), selfClosing, true
}

func escapeAttrValue(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch r {
		case '"':
			b.WriteString("&quot;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func findOpenTag(stack []string, name string) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if strings.EqualFold(stack[i], name) {
			return i
		}
	}
	return -1
}

func isHTMLVoidTag(name string) bool {
	switch strings.ToLower(name) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "meta", "param", "track", "wbr":
		return true
	}
	return false
}

// findTagEnd 找到开始/结束标签的 >，只在 = 后面的引号才视为属性值的引号，
// 避免把未加引号属性值里的撇号误判成引号。
func findTagEnd(s string, start int) int {
	var quote byte
	prevNonSpace := byte(0)
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			if prevNonSpace == '=' {
				quote = c
			}
		case '>':
			return i
		}
		if !isXMLSpace(c) {
			prevNonSpace = c
		}
	}
	return -1
}

// findDeclarationEnd 找到 <!DOCTYPE ...> 这类声明的结束位置（忽略内部子集中的 >）。
func findDeclarationEnd(s string, start int) int {
	depth := 0
	var quote byte
	for i := start + 2; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case '>':
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func parseLeadingName(s string) (string, bool) {
	if len(s) == 0 || !isNameStartByte(s[0]) {
		return "", false
	}
	i := 1
	for i < len(s) && isNameCharByte(s[i]) {
		i++
	}
	return s[:i], true
}

func isValidXMLName(name string) bool {
	if name == "" || !isNameStartByte(name[0]) {
		return false
	}
	for i := 1; i < len(name); i++ {
		if !isNameCharByte(name[i]) {
			return false
		}
	}
	return true
}

func isNameStartByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == ':' || c >= 0x80
}

func isNameCharByte(c byte) bool {
	return isNameStartByte(c) || (c >= '0' && c <= '9') || c == '-' || c == '.'
}

func isXMLChar(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

func isXMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func isASCIIAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isDigitForBase(c byte, base int) bool {
	if c >= '0' && c <= '9' {
		return true
	}
	if base == 16 {
		return (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
	}
	return false
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}
