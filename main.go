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

	"github.com/thiagoelg/signoff/internal/launch"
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

It uses the logins of the GitHub CLI. Run "gh auth login" once per host,
including GitHub Enterprise hosts.

Flags:
`

// formerName is what the program was called before. Its folders may still hold
// the settings, the board and the drafts of the user.
const formerName = "gitenizer"

type options struct {
	port     int
	readOnly bool
	noOpen   bool
	browser  bool
	idle     time.Duration
	dataDir  string
	demo     bool
	mcp      bool
	target   string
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
	fs.DurationVar(&o.idle, "idle", 30*time.Minute, "exit after this long without an open window (0 never exits)")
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
	o, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		err = run(o)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "signoff:", err)
		os.Exit(1)
	}
}

func linkTo(i launch.Instance, route string) string {
	link := i.URL + "/?token=" + i.Token
	if route != "" {
		link += "&open=" + route
	}
	return link
}

func (o options) open(i launch.Instance) error {
	link := linkTo(i, o.target)
	if o.noOpen {
		fmt.Println(link)
		return nil
	}
	fmt.Println("Signoff is running at", i.URL)
	return launch.Open(link, o.browser)
}

// announcement is the file that says how to reach the running server. A server
// keeps its mode, so each mode has its own file.
func (o options) announcement(data string) string {
	if o.readOnly {
		return filepath.Join(data, "instance-read-only.json")
	}
	return filepath.Join(data, "instance.json")
}

func run(o options) error {
	data, cache, err := o.dirs()
	if err != nil {
		return err
	}
	announcement := o.announcement(data)
	if o.mcp {
		return serveMCP(o, announcement)
	}
	if running := launch.Running(announcement); running != nil {
		return o.open(*running)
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
	handler := server.New(built.app, instance.Token, web.Files())
	if err := launch.Announce(announcement, instance); err != nil {
		return err
	}
	defer launch.Withdraw(announcement)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	if err := o.open(instance); err != nil {
		fmt.Fprintln(os.Stderr, "cannot open a browser:", err)
		fmt.Println(linkTo(instance, o.target))
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case err := <-failed:
			return err
		case <-ctx.Done():
			return srv.Close()
		case <-tick.C:
			if o.idle > 0 && handler.IdleFor() > o.idle {
				return srv.Close()
			}
		}
	}
}
