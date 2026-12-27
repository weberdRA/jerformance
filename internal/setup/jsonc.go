// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package setup installs and removes hook entries in other programs' settings.
package setup

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// The editor below changes single array elements or members in place. Everything
// else in the file, including comments, order and spacing, stays byte for byte.

type node struct {
	kind       byte // '{', '[', or 0 for a scalar
	start, end int  // src[start:end]
	keys       []member
	items      []*node
}

type member struct {
	key   string
	start int
	val   *node
}

type parser struct {
	s []byte
	i int
}

func (p *parser) ws() error {
	for p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			p.i++
		case bytes.HasPrefix(p.s[p.i:], []byte("//")):
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		case bytes.HasPrefix(p.s[p.i:], []byte("/*")):
			n := bytes.Index(p.s[p.i+2:], []byte("*/"))
			if n < 0 {
				return errors.New("unterminated comment")
			}
			p.i += n + 4
		default:
			return nil
		}
	}
	return nil
}

func (p *parser) str() (string, error) {
	st := p.i
	for p.i++; p.i < len(p.s); p.i++ {
		switch p.s[p.i] {
		case '\\':
			p.i++
		case '"':
			p.i++
			return string(p.s[st+1 : p.i-1]), nil
		case '\n':
			return "", fmt.Errorf("line break inside a string at byte %d", p.i)
		}
	}
	return "", errors.New("unterminated string")
}

func (p *parser) value(depth int) (*node, error) {
	if err := p.ws(); err != nil {
		return nil, err
	}
	if p.i >= len(p.s) || depth > 200 {
		return nil, errors.New("unexpected end of file")
	}
	n := &node{start: p.i}
	switch c := p.s[p.i]; c {
	case '"':
		if _, err := p.str(); err != nil {
			return nil, err
		}
	case '{', '[':
		n.kind = c
		closer := byte('}')
		if c == '[' {
			closer = ']'
		}
		p.i++
		for {
			if err := p.ws(); err != nil {
				return nil, err
			}
			if p.i >= len(p.s) {
				return nil, errors.New("unexpected end of file")
			}
			if p.s[p.i] == closer {
				p.i++
				break
			}
			if len(n.keys)+len(n.items) > 0 {
				if p.s[p.i] != ',' {
					return nil, fmt.Errorf("expected a comma at byte %d", p.i)
				}
				p.i++
				if err := p.ws(); err != nil {
					return nil, err
				}
				if p.i < len(p.s) && p.s[p.i] == closer { // trailing comma
					p.i++
					break
				}
			}
			at := p.i
			key := ""
			if c == '{' {
				if p.i >= len(p.s) || p.s[p.i] != '"' {
					return nil, fmt.Errorf("expected a name at byte %d", p.i)
				}
				var err error
				if key, err = p.str(); err != nil {
					return nil, err
				}
				if err = p.ws(); err != nil {
					return nil, err
				}
				if p.i >= len(p.s) || p.s[p.i] != ':' {
					return nil, fmt.Errorf("expected a colon at byte %d", p.i)
				}
				p.i++
			}
			v, err := p.value(depth + 1)
			if err != nil {
				return nil, err
			}
			if c == '{' {
				n.keys = append(n.keys, member{key, at, v})
			} else {
				n.items = append(n.items, v)
			}
		}
	default:
		for p.i < len(p.s) && !bytes.ContainsRune([]byte(" \t\r\n,]}/"), rune(p.s[p.i])) {
			p.i++
		}
		if p.i == n.start {
			return nil, fmt.Errorf("unexpected character at byte %d", p.i)
		}
	}
	n.end = p.i
	return n, nil
}

func parse(src []byte) (*node, error) {
	p := &parser{s: src}
	n, err := p.value(0)
	if err != nil {
		return nil, err
	}
	if err = p.ws(); err != nil {
		return nil, err
	}
	if p.i != len(src) {
		return nil, fmt.Errorf("unexpected text after the end at byte %d", p.i)
	}
	return n, nil
}

func (n *node) get(key string) *node {
	for _, m := range n.keys {
		if m.key == key {
			return m.val
		}
	}
	return nil
}

func (n *node) starts() []int {
	var out []int
	for _, m := range n.keys {
		out = append(out, m.start)
	}
	for _, v := range n.items {
		out = append(out, v.start)
	}
	return out
}

func (n *node) ends() []int {
	var out []int
	for _, m := range n.keys {
		out = append(out, m.val.end)
	}
	for _, v := range n.items {
		out = append(out, v.end)
	}
	return out
}

func splice(src []byte, a, b int, with string) []byte {
	return append(append(append([]byte{}, src[:a]...), with...), src[b:]...)
}

func lineIndent(src []byte, at int) string {
	ls := bytes.LastIndexByte(src[:at], '\n') + 1
	e := ls
	for e < len(src) && (src[e] == ' ' || src[e] == '\t') {
		e++
	}
	return string(src[ls:e])
}

// add appends text as the last child of container n.
func add(src []byte, n *node, text string) []byte {
	base := lineIndent(src, n.start)
	unit := "  "
	if ends := n.ends(); len(ends) > 0 {
		in := lineIndent(src, n.starts()[0])
		if in == base {
			in = base + unit
		}
		return splice(src, ends[len(ends)-1], ends[len(ends)-1], ",\n"+reindent(text, in))
	}
	// keep comments that sit in an otherwise empty container
	return splice(src, n.start+1, n.end-1, strings.TrimRight(string(src[n.start+1:n.end-1]), " \t\r\n")+"\n"+reindent(text, base+unit)+"\n"+base)
}

func reindent(text, indent string) string {
	return indent + strings.ReplaceAll(text, "\n", "\n"+indent)
}

// drop removes child number i of container n with one adjoining comma.
func drop(src []byte, n *node, i int) []byte {
	st, en := n.starts(), n.ends()
	a, b := st[i], en[i]
	if i+1 < len(st) {
		// keep a comment that belongs to the next element
		p := &parser{s: src, i: b}
		p.ws()
		b = p.i + 1
		for b < len(src) && (src[b] == ' ' || src[b] == '\t' || src[b] == '\r') {
			b++
		}
		if b < len(src) && src[b] == '\n' {
			b++
			for b < len(src) && (src[b] == ' ' || src[b] == '\t') {
				b++
			}
		}
	} else if i > 0 {
		p := &parser{s: src, i: en[i-1]}
		p.ws()
		if p.i < len(src) && src[p.i] == ',' {
			src = splice(src, p.i, p.i+1, "")
			a, b = a-1, b-1
		}
		for a > 0 && bytes.IndexByte([]byte(" \t\r\n"), src[a-1]) >= 0 {
			a--
		}
	} else {
		for a > n.start+1 && bytes.IndexByte([]byte(" \t\r\n"), src[a-1]) >= 0 {
			a--
		}
		for b < len(src) && bytes.IndexByte([]byte(" \t\r\n"), src[b]) >= 0 {
			b++
		}
	}
	return splice(src, a, b, "")
}
