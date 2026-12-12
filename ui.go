package main

// Terminal look, in the style of the Selkies Forge CLI: gradient banner, ↑↓ menus with a ❯ cursor,
// ✔ ! ✘ status lines, and a cleared screen for every menu.

import (
	_ "embed"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

//go:embed logo.txt
var logo string

const (
	cReset = "\x1b[0m"
	cB     = "\x1b[1m"
	cDim   = "\x1b[90m"
	cWht   = "\x1b[97m"
	cGrn   = "\x1b[92m"
	cRed   = "\x1b[91m"
	cYel   = "\x1b[93m"
	cHide  = "\x1b[?25l"
	cShow  = "\x1b[?25h"
)

var color = os.Getenv("NO_COLOR") == ""

func out(s string)  { fmt.Fprint(os.Stdout, strings.ReplaceAll(s, "\n", "\r\n")) }
func clear()        { out("\x1b[2J\x1b[3J\x1b[H") }
func ok(s string)   { out("  " + cGrn + "✔" + cReset + " " + s + "\n") }
func warn(s string) { out("  " + cYel + "!" + cReset + " " + s + "\n") }
func bad(s string)  { out("  " + cRed + "✘" + cReset + " " + s + "\n") }
func info(s string) { out("  " + cDim + "·" + cReset + " " + s + "\n") }

func termSize() (int, int) {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w < 20 {
		return 80, 24
	}
	return w, h
}

// grey → white, per column
func grad(s string, total int) string {
	if !color {
		return s
	}
	var b strings.Builder
	i := 0
	for _, r := range s {
		if r == ' ' {
			b.WriteRune(r)
		} else {
			t := float64(i) / float64(max(1, total))
			if t > 1 {
				t = 1
			}
			v := int(110 + 145*t)
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%c", v, v, v, r)
		}
		i++
	}
	return b.String() + cReset
}

func banner(sub string) {
	lines := strings.Split(strings.TrimRight(logo, "\n "), "\n")
	w := 0
	for _, l := range lines {
		w = max(w, utf8.RuneCountInString(l))
	}
	cols, _ := termSize()
	out("\n")
	if cols >= w+4 {
		for _, l := range lines {
			out("  " + grad(l, w) + "\n")
		}
	} else {
		out("  " + grad("▲ A N T I P L E X", 18) + "\n")
	}
	out("  " + cDim + sub + cReset + "\n\n")
}

// raw-mode key reader shared by menus and fields
type keys struct{ buf []byte }

func (k *keys) next() string {
	for {
		if len(k.buf) == 0 {
			b := make([]byte, 64)
			n, err := os.Stdin.Read(b)
			if err != nil || n == 0 {
				return "ctrl-c"
			}
			k.buf = b[:n]
		}
		b := k.buf
		switch {
		case b[0] == 0x1b && len(b) >= 3 && (b[1] == '[' || b[1] == 'O'):
			k.buf = b[3:]
			switch b[2] {
			case 'A':
				return "up"
			case 'B':
				return "down"
			case 'C':
				return "right"
			case 'D':
				return "left"
			}
			// skip the rest of longer sequences (e.g. "\x1b[5~")
			for len(k.buf) > 0 && (k.buf[0] >= '0' && k.buf[0] <= '9' || k.buf[0] == ';' || k.buf[0] == '~') {
				k.buf = k.buf[1:]
			}
			continue
		case b[0] == 0x1b:
			k.buf = b[1:]
			return "esc"
		case b[0] == '\r' || b[0] == '\n':
			k.buf = b[1:]
			return "enter"
		case b[0] == 0x7f || b[0] == 8:
			k.buf = b[1:]
			return "backspace"
		case b[0] == 3:
			k.buf = b[1:]
			return "ctrl-c"
		case b[0] == 0x15:
			k.buf = b[1:]
			return "ctrl-u"
		case b[0] < 32:
			k.buf = b[1:]
			continue
		}
		r, size := utf8.DecodeRune(b)
		k.buf = b[size:]
		return string(r)
	}
}

type item struct{ label, hint, value string }

// menu returns the chosen value, or "" when the person backs out.
func menu(kb *keys, head func(), title string, items []item) string {
	sel := 0
	for {
		clear()
		head()
		out("  " + cB + cWht + title + cReset + "\n")
		out("  " + cDim + "↑↓ move · enter choose · q quit" + cReset + "\n\n")
		for i, it := range items {
			if i == sel {
				out(fmt.Sprintf("  %s❯%s %s%s%-24s%s %s%s%s\n", cWht, cReset, cB, cWht, it.label, cReset, "\x1b[37m", it.hint, cReset))
			} else {
				out(fmt.Sprintf("    %-24s %s%s%s\n", it.label, cDim, it.hint, cReset))
			}
		}
		out(cHide)
		switch k := kb.next(); k {
		case "up", "k":
			sel = (sel + len(items) - 1) % len(items)
		case "down", "j":
			sel = (sel + 1) % len(items)
		case "enter", "right":
			out(cShow)
			return items[sel].value
		case "q", "esc", "ctrl-c":
			out(cShow)
			return ""
		default:
			if len(k) == 1 && k[0] >= '1' && k[0] <= '9' && int(k[0]-'1') < len(items) {
				out(cShow)
				return items[k[0]-'1'].value
			}
		}
	}
}

// field reads one line; mask hides it. ok=false when Esc / Ctrl-C.
func field(kb *keys, label string, mask bool, maxLen int) (string, bool) {
	var v []rune
	draw := func() {
		shown := string(v)
		if mask {
			shown = strings.Repeat("•", len(v))
		}
		out("\r\x1b[2K  " + cB + label + cReset + " " + shown)
	}
	out(cShow)
	draw()
	for {
		switch k := kb.next(); k {
		case "enter":
			out("\n")
			return string(v), true
		case "esc", "ctrl-c":
			out("\n")
			return "", false
		case "backspace":
			if len(v) > 0 {
				v = v[:len(v)-1]
			}
		case "ctrl-u":
			v = v[:0]
		case "up", "down", "left", "right":
		default:
			if utf8.RuneCountInString(k) == 1 && len(v) < maxLen {
				v = append(v, []rune(k)...)
			}
		}
		draw()
	}
}

func confirm(kb *keys, q string) bool {
	out("  " + cB + q + cReset + " " + cDim + "(y/N)" + cReset + " ")
	for {
		switch kb.next() {
		case "y", "Y":
			out("y\n")
			return true
		case "n", "N", "enter", "esc", "ctrl-c":
			out("n\n")
			return false
		}
	}
}

func pause(kb *keys, msg string) {
	out("\n  " + cDim + msg + cReset)
	kb.next()
}
