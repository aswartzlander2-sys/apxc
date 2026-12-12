package main

// Auto-update from the private GitHub repo's releases. The installer saves a GitHub token in
// ~/.apxc/token (or set APXC_TOKEN / GH_TOKEN, or be signed in with the gh CLI).

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const repo = "aswartzlander2-sys/apxc"

func token() string {
	for _, k := range []string{"APXC_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	if b, err := os.ReadFile(filepath.Join(home(), "token")); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		return strings.TrimSpace(string(b))
	}
	if out, err := exec.Command("gh", "auth", "token").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func newer(a, b string) bool { // is a newer than b?
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// update checks the latest release. force=false: at most every 6 hours, silent on errors.
func update(force bool) error {
	stamp := filepath.Join(home(), "last-update-check")
	if !force && os.Getenv("APXC_NO_UPDATE") != "" {
		return nil
	}
	if !force {
		if st, err := os.Stat(stamp); err == nil && time.Since(st.ModTime()) < 6*time.Hour {
			return nil
		}
	}
	os.WriteFile(stamp, []byte(time.Now().UTC().Format(time.RFC3339)), 0o600)
	tok := token()
	if tok == "" {
		if force {
			return fmt.Errorf("no GitHub token: run the installer again, or set APXC_TOKEN")
		}
		return errNoToken
	}
	cl := &http.Client{Timeout: 4 * time.Second}
	if force {
		cl.Timeout = 60 * time.Second
	}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := cl.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach GitHub: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("GitHub answered %d (is the token allowed to read %s?)", res.StatusCode, repo)
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return err
	}
	if !newer(rel.Tag, Version) {
		if force {
			fmt.Println("  ✔ apxc " + Version + " is the newest version")
		}
		return nil
	}
	want := fmt.Sprintf("apxc-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	url := ""
	for _, a := range rel.Assets {
		if a.Name == want {
			url = a.URL
		}
	}
	if url == "" {
		return fmt.Errorf("release %s has no build for %s/%s", rel.Tag, runtime.GOOS, runtime.GOARCH)
	}
	fmt.Printf("  · updating apxc %s → %s…\n", Version, strings.TrimPrefix(rel.Tag, "v"))
	req, _ = http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/octet-stream")
	cl.Timeout = 5 * time.Minute
	dl, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer dl.Body.Close()
	if dl.StatusCode != 200 {
		return fmt.Errorf("download failed (%d)", dl.StatusCode)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, _ = filepath.EvalSymlinks(self)
	tmp := self + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("can't write %s: %v", tmp, err)
	}
	if _, err := io.Copy(f, dl.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	f.Close()
	if runtime.GOOS == "windows" {
		os.Remove(self + ".old")
		if err := os.Rename(self, self+".old"); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, self); err != nil {
		return err
	}
	fmt.Printf("  ✔ apxc updated to %s\n", strings.TrimPrefix(rel.Tag, "v"))
	if !force { // carry on with the new version
		if runtime.GOOS == "windows" {
			c := exec.Command(self, os.Args[1:]...)
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			c.Env = append(os.Environ(), "APXC_NO_UPDATE=1")
			if c.Run() == nil {
				os.Exit(0)
			}
			os.Exit(1)
		}
		syscall.Exec(self, os.Args, append(os.Environ(), "APXC_NO_UPDATE=1"))
	}
	return nil
}
