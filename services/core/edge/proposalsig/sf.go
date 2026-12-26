package proposalsig

// A strict parser and serializer for the parts of RFC 8941 (Structured Field Values for HTTP) that RFC 9421's Signature-Input and Signature fields and
// RFC 9530's Content-Digest field use: a Dictionary whose members are Items or Inner Lists, with Parameters. RFC 9421 §7.5.3 asks for a fully compliant
// parser; this one follows RFC 8941 §4.2 step by step, and is stricter in one place only: a key repeated in a Dictionary or in Parameters is an error, where
// RFC 8941 keeps the last one, because which copy counts would then be the request's choice.

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

var errSF = errors.New("structured field")

type sfKind int

const (
	sfInteger sfKind = iota + 1
	sfDecimal
	sfString
	sfToken
	sfBytes
	sfBoolean
)

// sfBare is a Bare Item (RFC 8941 §3.3).
type sfBare struct {
	kind sfKind
	i    int64  // sfInteger
	s    string // sfString, sfToken; sfDecimal as written
	b    []byte // sfBytes
	t    bool   // sfBoolean
}

type sfParam struct {
	key string
	val sfBare
}

type sfItem struct {
	bare   sfBare
	params []sfParam
}

// sfMember is a Dictionary member: an Item, or an Inner List when inner is true.
type sfMember struct {
	key    string
	inner  bool
	item   sfItem   // !inner
	list   []sfItem // inner
	params []sfParam
}

type sfParser struct {
	s string
	i int
}

func (p *sfParser) eof() bool  { return p.i >= len(p.s) }
func (p *sfParser) peek() byte { return p.s[p.i] }
func (p *sfParser) sp() {
	for !p.eof() && p.peek() == ' ' {
		p.i++
	}
}
func (p *sfParser) ows() {
	for !p.eof() && (p.peek() == ' ' || p.peek() == '\t') {
		p.i++
	}
}

// parseDictionary is RFC 8941 §4.2.2 with the leading and trailing SP removal of §4.2 steps 2 and 5.
func parseDictionary(s string) ([]sfMember, error) {
	p := &sfParser{s: s}
	p.sp()
	var out []sfMember
	seen := map[string]bool{}
	for !p.eof() {
		k, err := p.key()
		if err != nil {
			return nil, err
		}
		if seen[k] {
			return nil, errSF
		}
		seen[k] = true
		m := sfMember{key: k}
		if !p.eof() && p.peek() == '=' {
			p.i++
			if !p.eof() && p.peek() == '(' {
				m.inner = true
				if m.list, m.params, err = p.innerList(); err != nil {
					return nil, err
				}
			} else if m.item, err = p.item(); err != nil {
				return nil, err
			}
		} else {
			params, err := p.parameters()
			if err != nil {
				return nil, err
			}
			m.item = sfItem{bare: sfBare{kind: sfBoolean, t: true}, params: params}
		}
		out = append(out, m)
		p.ows()
		if p.eof() {
			return out, nil
		}
		if p.peek() != ',' {
			return nil, errSF
		}
		p.i++
		p.ows()
		if p.eof() {
			return nil, errSF // a trailing comma
		}
	}
	return out, nil
}

// innerList is RFC 8941 §4.2.1.2.
func (p *sfParser) innerList() ([]sfItem, []sfParam, error) {
	p.i++ // "("
	var items []sfItem
	for !p.eof() {
		p.sp()
		if p.eof() {
			break
		}
		if p.peek() == ')' {
			p.i++
			params, err := p.parameters()
			return items, params, err
		}
		it, err := p.item()
		if err != nil {
			return nil, nil, err
		}
		items = append(items, it)
		if p.eof() || (p.peek() != ' ' && p.peek() != ')') {
			return nil, nil, errSF
		}
	}
	return nil, nil, errSF
}

// item is RFC 8941 §4.2.3.
func (p *sfParser) item() (sfItem, error) {
	b, err := p.bareItem()
	if err != nil {
		return sfItem{}, err
	}
	params, err := p.parameters()
	return sfItem{bare: b, params: params}, err
}

// parameters is RFC 8941 §4.2.3.2, refusing a repeated key.
func (p *sfParser) parameters() ([]sfParam, error) {
	var out []sfParam
	seen := map[string]bool{}
	for !p.eof() && p.peek() == ';' {
		p.i++
		p.sp()
		k, err := p.key()
		if err != nil {
			return nil, err
		}
		if seen[k] {
			return nil, errSF
		}
		seen[k] = true
		v := sfBare{kind: sfBoolean, t: true}
		if !p.eof() && p.peek() == '=' {
			p.i++
			if v, err = p.bareItem(); err != nil {
				return nil, err
			}
		}
		out = append(out, sfParam{key: k, val: v})
	}
	return out, nil
}

// key is RFC 8941 §4.2.3.3.
func (p *sfParser) key() (string, error) {
	if p.eof() || !(p.peek() >= 'a' && p.peek() <= 'z' || p.peek() == '*') {
		return "", errSF
	}
	start := p.i
	for !p.eof() {
		c := p.peek()
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' || c == '*' {
			p.i++
			continue
		}
		break
	}
	return p.s[start:p.i], nil
}

// bareItem is RFC 8941 §4.2.3.1.
func (p *sfParser) bareItem() (sfBare, error) {
	if p.eof() {
		return sfBare{}, errSF
	}
	switch c := p.peek(); {
	case c == '-' || c >= '0' && c <= '9':
		return p.number()
	case c == '"':
		return p.str()
	case c == '*' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
		return p.token()
	case c == ':':
		return p.bytes()
	case c == '?':
		return p.boolean()
	}
	return sfBare{}, errSF
}

// number is RFC 8941 §4.2.4.
func (p *sfParser) number() (sfBare, error) {
	start := p.i
	if p.peek() == '-' {
		p.i++
	}
	if p.eof() || p.peek() < '0' || p.peek() > '9' {
		return sfBare{}, errSF
	}
	digits, dot := 0, -1
	for !p.eof() {
		c := p.peek()
		if c >= '0' && c <= '9' {
			digits++
			p.i++
		} else if c == '.' && dot < 0 {
			if digits > 12 {
				return sfBare{}, errSF
			}
			dot = digits
			p.i++
		} else {
			break
		}
		if digits > 15 {
			return sfBare{}, errSF
		}
	}
	text := p.s[start:p.i]
	if dot < 0 {
		v, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return sfBare{}, errSF
		}
		return sfBare{kind: sfInteger, i: v}, nil
	}
	if strings.HasSuffix(text, ".") || digits-dot > 3 {
		return sfBare{}, errSF
	}
	return sfBare{kind: sfDecimal, s: text}, nil
}

// str is RFC 8941 §4.2.5.
func (p *sfParser) str() (sfBare, error) {
	p.i++
	var b strings.Builder
	for !p.eof() {
		c := p.peek()
		p.i++
		switch {
		case c == '\\':
			if p.eof() {
				return sfBare{}, errSF
			}
			n := p.peek()
			p.i++
			if n != '"' && n != '\\' {
				return sfBare{}, errSF
			}
			b.WriteByte(n)
		case c == '"':
			return sfBare{kind: sfString, s: b.String()}, nil
		case c < 0x20 || c > 0x7e:
			return sfBare{}, errSF
		default:
			b.WriteByte(c)
		}
	}
	return sfBare{}, errSF
}

// token is RFC 8941 §4.2.6.
func (p *sfParser) token() (sfBare, error) {
	start := p.i
	p.i++
	for !p.eof() {
		c := p.peek()
		if c > 0x20 && c < 0x7f && !strings.ContainsRune(`"(),;<=>?@[\]{}`, rune(c)) || c == ':' || c == '/' {
			p.i++
			continue
		}
		break
	}
	return sfBare{kind: sfToken, s: p.s[start:p.i]}, nil
}

// bytes is RFC 8941 §4.2.7. Padding is required (the strict form); RFC 8941 lets a parser accept its absence, and Noema's profile does not.
func (p *sfParser) bytes() (sfBare, error) {
	p.i++
	end := strings.IndexByte(p.s[p.i:], ':')
	if end < 0 {
		return sfBare{}, errSF
	}
	enc := p.s[p.i : p.i+end]
	p.i += end + 1
	for i := 0; i < len(enc); i++ {
		c := enc[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=') {
			return sfBare{}, errSF
		}
	}
	b, err := base64.StdEncoding.Strict().DecodeString(enc)
	if err != nil {
		return sfBare{}, errSF
	}
	return sfBare{kind: sfBytes, b: b}, nil
}

// boolean is RFC 8941 §4.2.8.
func (p *sfParser) boolean() (sfBare, error) {
	p.i++
	if p.eof() || p.peek() != '0' && p.peek() != '1' {
		return sfBare{}, errSF
	}
	v := p.peek() == '1'
	p.i++
	return sfBare{kind: sfBoolean, t: v}, nil
}

// serializeInnerList is RFC 8941 §4.1.1.1 with §4.1.1.2 and §4.1.3: the strict form RFC 9421 §2.3 uses for @signature-params.
func serializeInnerList(items []sfItem, params []sfParam) string {
	var b strings.Builder
	b.WriteByte('(')
	for i, it := range items {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(serializeBare(it.bare))
		b.WriteString(serializeParams(it.params))
	}
	b.WriteByte(')')
	b.WriteString(serializeParams(params))
	return b.String()
}

func serializeParams(ps []sfParam) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteByte(';')
		b.WriteString(p.key)
		if !(p.val.kind == sfBoolean && p.val.t) {
			b.WriteByte('=')
			b.WriteString(serializeBare(p.val))
		}
	}
	return b.String()
}

func serializeBare(v sfBare) string {
	switch v.kind {
	case sfInteger:
		return strconv.FormatInt(v.i, 10)
	case sfString:
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v.s) + `"`
	case sfBytes:
		return ":" + base64.StdEncoding.EncodeToString(v.b) + ":"
	case sfBoolean:
		if v.t {
			return "?1"
		}
		return "?0"
	default: // sfToken as written; sfDecimal is never serialized (the profile accepts none)
		return v.s
	}
}
