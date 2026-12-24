// Command signoff is a fast, keyboard-driven review tool for GitHub pull requests.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/install"
	"github.com/thiagoelg/signoff/internal/launch"
	"github.com/thiagoelg/signoff/internal/notify"
	"github.com/thiagoelg/signoff/internal/server"
	"github.com/thiagoelg/signoff/internal/store"
	"github.com/thiagoelg/signoff/web"
)

var version = "dev"

const usage = `Signoff reviews GitHub pull requests, fast.

Usage:
  signoff [flags] [pull request]   open the board, or a pull request by URL or owner/repo#1
  signoff demo [flags]             try everything on a fake GitHub that runs on this machine
  signoff mcp [flags]              let agents read pull requests and draft reviews, over stdio
  signoff install                  add Signoff to the app launcher (Linux)
  signoff uninstall                remove it from there, but keep settings and drafts

It uses the logins of the GitHub CLI. The first start leads you through
everything that is missing, and logs you in.

Flags:
`

// formerName is what the program was called before. Its folders may still hold
// the settings, the board and the drafts of the user.
const formerName = "gitenizer"

const closeTimeout = 5 * time.Second

type options struct {
	port        int
	readOnly    bool
	noOpen      bool
	browser     bool
	keepRunning bool
	hidden      bool
	dataDir     string
	demo        bool
	mcp         bool
	target      string
}

func parseOptions(args []string) (options, error) {
	var o options
	for ; len(args) > 0 && (args[0] == "demo" || args[0] == "mcp"); args = args[1:] {
		o.demo = o.demo || args[0] == "demo"
		o.mcp = o.mcp || args[0] == "mcp"
	}
	fs := flag.NewFlagSet("signoff", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}
	fs.IntVar(&o.port, "port", 0, "port to listen on (0 picks a free one)")
	fs.BoolVar(&o.readOnly, "read-only", false, "never change anything on GitHub")
	fs.BoolVar(&o.noOpen, "no-open", false, "print the address instead of opening a window")
	fs.BoolVar(&o.browser, "browser", false, "open a normal browser tab instead of an app window")
	fs.BoolVar(&o.keepRunning, "keep-running", false, "keep running after the last window has closed, even without a tray icon")
	fs.BoolVar(&o.hidden, strings.TrimLeft(install.Hidden, "-"), false, "start in the system tray, without a window")
	fs.StringVar(&o.dataDir, "data-dir", "", "folder for settings, drafts and caches")
	showVersion := fs.Bool("version", false, "print the version")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if *showVersion {
		fmt.Println("signoff", version)
		return o, flag.ErrHelp
	}
	if fs.NArg() > 0 {
		route, err := launch.Route(fs.Arg(0))
		if err != nil {
			return o, err
		}
		o.target = route
	}
	return o, nil
}

func (o options) dirs() (data, cache string, err error) {
	if o.dataDir != "" {
		return filepath.Join(o.dataDir, "data"), filepath.Join(o.dataDir, "cache"), nil
	}
	name := "signoff"
	if o.demo {
		name = "signoff-demo"
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		return "", "", err
	}
	data, cache = filepath.Join(config, name), filepath.Join(cacheRoot, name)
	former := strings.Replace(name, "signoff", formerName, 1)
	err = errors.Join(
		store.TakeOver(filepath.Join(config, former), data),
		store.TakeOver(filepath.Join(cacheRoot, former), cache),
	)
	return data, cache, err
}

func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "install":
			exit(installProgram())
		case "uninstall":
			exit(install.Remove())
		}
	}
	o, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		err = run(o)
	}
	exit(err)
}

func exit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "signoff:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// places returns the file that says how to reach the running server, and the
// folder for the browser of its windows. A server keeps its mode, so each mode has its own.
func (o options) places(data, cache string) (announcement, profile string) {
	if o.readOnly {
		return filepath.Join(data, "instance-read-only.json"), filepath.Join(cache, "window-read-only")
	}
	return filepath.Join(data, "instance.json"), filepath.Join(cache, "window")
}

func run(o options) error {
	data, cache, err := o.dirs()
	if err != nil {
		return err
	}
	announcement, profile := o.places(data, cache)
	if o.mcp {
		return serveMCP(o, announcement)
	}
	if running := launch.Running(announcement); running != nil {
		return o.join(*running)
	}
	built, err := build(o, data, cache)
	if err != nil {
		return err
	}
	defer built.close()
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", o.port))
	if err != nil {
		return err
	}
	instance := launch.Instance{URL: "http://" + listener.Addr().String(), Token: rand.Text()}
	windows := &desktop{url: instance.URL, profile: profile}
	handler := server.New(built.app, instance.Token, web.Files(), windows)
	windows.signInCode = handler.SignInCode
	// The demo makes new commits with every start, which are no news.
	if !o.noOpen && !o.demo {
		if notifier, err := notify.New(); err == nil {
			built.app.OnNews = func(news core.News) {
				for _, note := range notesOf(news, func(route string) { report(windows.OpenWindow(route, o.browser)) }) {
					report(notifier.Show(note))
				}
			}
		}
	}
	if err := launch.Announce(announcement, instance); err != nil {
		return err
	}
	defer launch.Withdraw(announcement, instance)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	switch {
	case o.noOpen:
		fmt.Println(linkTo(instance.URL, handler.SignInCode(), o.target))
	case !o.hidden:
		fmt.Println("Signoff is running at", instance.URL)
		if err := windows.OpenWindow(o.target, o.browser); err != nil {
			fmt.Fprintln(os.Stderr, "cannot open a browser:", err)
			fmt.Println(linkTo(instance.URL, handler.SignInCode(), o.target))
		}
	}
	serve := func(unused <-chan struct{}) error {
		select {
		case err := <-failed:
			return err
		case <-ctx.Done():
			windows.close()
			return srv.Close()
		case <-unused:
			// The window sends its last changes while it closes.
			finish, cancel := context.WithTimeout(context.Background(), closeTimeout)
			defer cancel()
			return srv.Shutdown(finish)
		}
	}
	if !o.noOpen && waitForTray(ctx, o.hidden) {
		return showTray(ctx, stop, func() error { return serve(nil) }, windows, built.app, o)
	}
	if o.keepRunning {
		return serve(nil)
	}
	return serve(handler.Unused())
}
