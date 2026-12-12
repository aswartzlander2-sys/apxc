// apxc — the client for apx (Antiplex) servers.
//
//	apxc <host>               connect (tries port 515, then 915)
//	apxc <host> -p <port>     connect on one port
//	apxc update               install the newest apxc now
//	apxc forget <host[:port]> forget a server's saved identity
//	apxc version
//
// apxc only connects, signs you in and relays your keyboard and the server's screen. Everything
// you see after signing in is drawn by the server; apxc never has the app's code.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

var Version = "0.1.0"

const rejected = "The information entered was rejected by the apx server"

func home() string {
	d, _ := os.UserHomeDir()
	p := filepath.Join(d, ".apxc")
	os.MkdirAll(p, 0o700)
	return p
}

func usage() {
	fmt.Printf(`apxc %s — the client for apx servers

Usage:
  apxc <host>                connect (tries port 515, then 915)
  apxc <host> -p <port>      connect on a specific port
  apxc update                install the newest version now
  apxc forget <host[:port]>  forget a server's saved identity
  apxc version               print the version
`, Version)
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 && term.IsTerminal(int(os.Stdin.Fd())) {
		os.Exit(homeMenu())
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage()
		return
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Println("apxc", Version)
		return
	case "update":
		if err := update(true); err != nil {
			fmt.Fprintln(os.Stderr, "  ✘ "+err.Error())
			os.Exit(1)
		}
		return
	case "forget":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		forget(args[1])
		return
	case "__selftest-update":
		return
	}

	host, port := "", 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-p" || a == "--port":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "  ✘ -p needs a port number")
				os.Exit(2)
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 1 || n > 65535 {
				fmt.Fprintln(os.Stderr, "  ✘ that isn't a port number")
				os.Exit(2)
			}
			port = n
			i++
		case strings.HasPrefix(a, "-p") && len(a) > 2:
			n, err := strconv.Atoi(a[2:])
			if err != nil || n < 1 || n > 65535 {
				fmt.Fprintln(os.Stderr, "  ✘ that isn't a port number")
				os.Exit(2)
			}
			port = n
		case host == "":
			host = strings.Trim(a, "[]")
		default:
			usage()
			os.Exit(2)
		}
	}
	if host == "" {
		usage()
		os.Exit(2)
	}

	update(false) // quiet background-style check (at most every few hours)
	os.Exit(connect(host, port))
}

// connect runs one session in raw mode and restores the terminal afterwards.
func connect(host string, port int) int {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, "  ✘ apxc needs to run in a terminal")
		return 1
	}
	old, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Fprintln(os.Stderr, "  ✘ could not use this terminal:", err)
		return 1
	}
	code := run(host, port)
	out(cShow + cReset)
	term.Restore(int(os.Stdin.Fd()), old)
	return code
}

// homeMenu is "apxc" on its own: connect, saved servers, update, forget, version.
func homeMenu() int {
	update(false)
	for {
		fd := int(os.Stdin.Fd())
		old, err := term.MakeRaw(fd)
		if err != nil {
			usage()
			return 1
		}
		kb := &keys{}
		head := func() { banner(fmt.Sprintf("apxc v%s · the client for apx servers", Version)) }
		items := []item{{"Connect to a server", "type its address", "connect"}}
		saved := savedHosts()
		for _, h := range saved {
			items = append(items, item{h.host, "saved server", "saved:" + h.addr})
		}
		items = append(items, item{"Update apxc", "get the newest version", "update"}, item{"Forget a server", "after it was reinstalled", "forget"},
			item{"Version", "apxc " + Version, "version"}, item{"Quit", "", "quit"})
		choice := menu(kb, head, "What do you want to do?", items)
		switch {
		case choice == "" || choice == "quit":
			clear()
			term.Restore(fd, old)
			return 0
		case choice == "connect":
			clear()
			head()
			out("  " + cB + cWht + "Connect to a server" + cReset + "\n  " + cDim + "Esc to go back" + cReset + "\n\n")
			h, ok1 := field(kb, "Address:", false, 253)
			if !ok1 || strings.TrimSpace(h) == "" {
				term.Restore(fd, old)
				continue
			}
			p, ok2 := field(kb, "Port (Enter for the usual):", false, 5)
			if !ok2 {
				term.Restore(fd, old)
				continue
			}
			term.Restore(fd, old)
			port, _ := strconv.Atoi(strings.TrimSpace(p))
			connect(strings.Trim(strings.TrimSpace(h), "[]"), port)
			pauseMenu()
		case strings.HasPrefix(choice, "saved:"):
			term.Restore(fd, old)
			hp := strings.TrimPrefix(choice, "saved:")
			h, ps, _ := net.SplitHostPort(hp)
			port, _ := strconv.Atoi(ps)
			connect(h, port)
			pauseMenu()
		case choice == "update":
			term.Restore(fd, old)
			clear()
			head()
			if err := update(true); err != nil {
				fmt.Println("  ✘ " + err.Error())
			}
			pauseMenu()
		case choice == "forget":
			if len(saved) == 0 {
				clear()
				head()
				info("No saved servers.")
				pause(kb, "press any key to go back")
				term.Restore(fd, old)
				continue
			}
			var fi []item
			for _, s := range saved {
				fi = append(fi, item{s.host, "forget its saved identity", s.addr})
			}
			v := menu(kb, head, "Forget which server?", fi)
			term.Restore(fd, old)
			if v != "" {
				clear()
				head()
				forget(v)
				pauseMenu()
			}
		case choice == "version":
			clear()
			head()
			out("  apxc " + Version + "\n")
			pause(kb, "press any key to go back")
			term.Restore(fd, old)
		default:
			term.Restore(fd, old)
		}
	}
}

func pauseMenu() {
	fd := int(os.Stdin.Fd())
	if old, err := term.MakeRaw(fd); err == nil {
		kb := &keys{}
		pause(kb, "press any key to go back to the menu")
		term.Restore(fd, old)
	}
}

type savedHost struct{ addr, host string }

func savedHosts() []savedHost {
	b, _ := os.ReadFile(knownFile())
	var out []savedHost
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 {
			h, _, err := net.SplitHostPort(f[0])
			if err != nil {
				h = f[0]
			}
			out = append(out, savedHost{f[0], h})
		}
	}
	return out
}

func run(host string, port int) int {
	kb := &keys{}
	head := func() { banner(fmt.Sprintf("apxc v%s · %s", Version, host)) }
	clear()
	head()
	info("Looking for an apx server at " + host + "…")

	ports := []int{515, 915}
	if port != 0 {
		ports = []int{port}
	}
	var conn *Conn
	var used int
	if _, err := net.LookupHost(host); err != nil {
		out("\n")
		bad("There is no path to " + host + ".")
		out("  " + cDim + "That name couldn’t be found. Check the spelling, or use the server’s IP address." + cReset + "\n\n")
		return 1
	}
	notApx := false
	for _, p := range ports {
		c, err := Dial(net.JoinHostPort(host, strconv.Itoa(p)), 6*time.Second)
		if err == nil {
			conn, used = c, p
			break
		}
		if errors.Is(err, errNotApx) {
			// something answered that isn't apx — usually a web proxy: try the same session over wss://
			notApx = true
			if c2, err2 := DialWeb(host, p, 8*time.Second); err2 == nil {
				conn, used = c2, p
				break
			}
		}
	}
	if conn == nil {
		out("\n")
		bad("There is no path to " + host + ".")
		if notApx {
			out("  " + cDim + "Something answered, but it isn’t an apx server — if that address is a router or relay," + cReset + "\n")
			out("  " + cDim + "it needs to forward the apx ports to the computer running Antiplex." + cReset + "\n\n")
		} else {
			out("  " + cDim + "No apx server is reachable there." + cReset + "\n\n")
		}
		return 1
	}
	defer conn.Close()
	addr := net.JoinHostPort(host, strconv.Itoa(used))

	// Server identity, like SSH's known_hosts.
	fp := Fingerprint(conn.HostKey)
	switch known := knownHost(addr); {
	case known == "":
		out("\n")
		warn("First time connecting to " + host + ".")
		out("  Server identity: " + cB + fp + cReset + "\n")
		out("  " + cDim + "If you were given this fingerprint by the server's owner, check that it matches." + cReset + "\n\n")
		if !confirm(kb, "Trust this server and continue?") {
			out("\n")
			return 1
		}
		saveHost(addr, fp)
	case known != fp:
		clear()
		head()
		bad("THE IDENTITY OF " + host + " HAS CHANGED.")
		out("\n  Someone could be pretending to be this server, or it was reinstalled.\n")
		out("  Saved:  " + known + "\n  Now:    " + fp + "\n\n")
		out("  If you know the server was reinstalled, run " + cB + "apxc forget " + host + cReset + " and connect again.\n\n")
		return 1
	}

	cols, rows := termSize()
	conn.JSON(map[string]any{"op": "hello", "client": "apxc", "version": Version, "cols": cols, "rows": rows, "term": os.Getenv("TERM")})
	hello, err := conn.RecvJSON(15 * time.Second)
	if err != nil || hello["op"] != "hello" {
		bad("There is no path to " + host + ".")
		return 1
	}
	name, _ := hello["name"].(string)
	signup, _ := hello["signup"].(bool)
	head = func() { banner(fmt.Sprintf("apxc v%s · %s · %s", Version, safeText(name), host)) }

	for {
		items := []item{}
		if signup {
			items = append(items, item{"Create an Account", "new to this server", "signup"})
		} else {
			items = append(items, item{"Create an Account", "sign-ups are closed here", "closed"})
		}
		items = append(items, item{"Log in as Client", "use your username and password", "login"}, item{"Quit", "", "quit"})
		choice := menu(kb, head, "Welcome to "+safeText(name), items)
		switch choice {
		case "", "quit":
			clear()
			return 0
		case "closed":
			clear()
			head()
			warn("This server isn't taking new accounts. Ask its owner for one.")
			pause(kb, "press any key to go back")
			continue
		}
		clear()
		head()
		var msg map[string]any
		if choice == "signup" {
			out("  " + cB + cWht + "Create an Account" + cReset + "\n  " + cDim + "Esc to go back" + cReset + "\n\n")
			user, ok1 := field(kb, "Username:", false, 32)
			if !ok1 {
				continue
			}
			disp, ok2 := field(kb, "Display name (optional):", false, 64)
			if !ok2 {
				continue
			}
			pw, ok3 := field(kb, "Password:", true, 256)
			if !ok3 {
				continue
			}
			pw2, ok4 := field(kb, "Password again:", true, 256)
			if !ok4 {
				continue
			}
			if pw != pw2 {
				out("\n")
				bad("The passwords don't match.")
				pause(kb, "press any key to go back")
				continue
			}
			msg = map[string]any{"op": "signup", "username": strings.TrimSpace(user), "display_name": strings.TrimSpace(disp), "password": pw}
		} else {
			out("  " + cB + cWht + "Log in as Client" + cReset + "\n  " + cDim + "Esc to go back" + cReset + "\n\n")
			user, ok1 := field(kb, "Username:", false, 64)
			if !ok1 {
				continue
			}
			pw, ok2 := field(kb, "Password:", true, 256)
			if !ok2 {
				continue
			}
			msg = map[string]any{"op": "login", "username": strings.TrimSpace(user), "password": pw}
		}
		out("\n")
		info("Checking with the server…")
		if err := conn.JSON(msg); err != nil {
			bad("The connection to " + host + " was lost.")
			return 1
		}
		res, err := conn.RecvJSON(60 * time.Second)
		if err != nil {
			bad("The connection to " + host + " was lost.")
			return 1
		}
		if res["op"] == "totp" {
			code, ok := field(kb, "Code from your authenticator app:", false, 10)
			if !ok {
				continue
			}
			conn.JSON(map[string]any{"op": "totp", "code": strings.TrimSpace(code)})
			if res, err = conn.RecvJSON(60 * time.Second); err != nil {
				bad("The connection to " + host + " was lost.")
				return 1
			}
		}
		if okv, _ := res["ok"].(bool); !okv {
			m, _ := res["message"].(string)
			if adm, _ := res["admin"].(bool); !adm && (m == "" || choice == "login") {
				m = rejected
			}
			bad(safeText(m))
			pause(kb, "press any key to go back")
			continue
		}
		// Signed in: from here apxc only relays.
		clear()
		return relay(conn, kb, host)
	}
}

// relay forwards keys to the server and the server's screen to this terminal, until it ends.
func relay(conn *Conn, kb *keys, host string) int {
	done := make(chan string, 2)
	if len(kb.buf) > 0 {
		conn.Send(tData, kb.buf)
		kb.buf = nil
	}
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(b)
			if err != nil {
				done <- ""
				return
			}
			if conn.Send(tData, b[:n]) != nil {
				return
			}
		}
	}()
	go func() {
		w, h := termSize()
		conn.Size(w, h)
		for {
			time.Sleep(400 * time.Millisecond)
			if nw, nh := termSize(); nw != w || nh != h {
				w, h = nw, nh
				if conn.Size(w, h) != nil {
					return
				}
			}
		}
	}()
	go func() {
		w := bufio.NewWriterSize(os.Stdout, 1<<16)
		for {
			t, p, err := conn.Recv()
			if err != nil {
				done <- "lost"
				return
			}
			switch t {
			case tData:
				w.Write(p)
				w.Flush()
			case tJSON:
				if strings.Contains(string(p), `"op":"bye"`) {
					done <- "bye"
					return
				}
			}
		}
	}()
	why := <-done
	clear()
	if why == "bye" {
		ok("Signed out of " + host + ".")
		out("\n")
		return 0
	}
	bad("The connection to " + host + " was closed.")
	out("\n")
	return 1
}

// keep anything the server sends as text from moving the cursor or changing the terminal
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

/* ---------- known servers ---------- */

func knownFile() string { return filepath.Join(home(), "known_hosts") }

func knownHost(addr string) string {
	b, _ := os.ReadFile(knownFile())
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && f[0] == addr {
			return f[1]
		}
	}
	return ""
}

func saveHost(addr, fp string) {
	f, err := os.OpenFile(knownFile(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintf(f, "%s %s\n", addr, fp)
		f.Close()
	}
}

func forget(target string) {
	b, _ := os.ReadFile(knownFile())
	var keep []string
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Fields(l)
		if len(f) == 2 && (f[0] == target || strings.HasPrefix(f[0], target+":") || strings.HasPrefix(f[0], "["+target+"]:")) {
			n++
			continue
		}
		if l != "" {
			keep = append(keep, l)
		}
	}
	os.WriteFile(knownFile(), []byte(strings.Join(keep, "\n")+"\n"), 0o600)
	if n == 0 {
		fmt.Println("  · nothing saved for", target)
	} else {
		fmt.Println("  ✔ forgot", target)
	}
}

var errNoToken = errors.New("no GitHub token")
