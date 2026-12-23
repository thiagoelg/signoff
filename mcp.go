package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/thiagoelg/signoff/internal/launch"
	"github.com/thiagoelg/signoff/internal/mcp"
)

// serveMCP talks to an agent on standard input and output. The work happens in
// the running Signoff, so that drafts show up in the open window at once.
func serveMCP(o options, announcement string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	connect := func(ctx context.Context) (*launch.Instance, error) {
		if i := launch.Running(announcement); i != nil {
			return i, nil
		}
		return launch.Start(ctx, announcement, o.serverArgs()...)
	}
	show := func(route string) error {
		i, err := connect(ctx)
		if err != nil {
			return err
		}
		return launch.Open(linkTo(*i, route), o.browser)
	}
	return mcp.Serve(ctx, mcp.New(version, connect, show))
}

func (o options) serverArgs() []string {
	var args []string
	if o.demo {
		args = append(args, "demo")
	}
	args = append(args, "--no-open", "--idle", o.idle.String())
	if o.readOnly {
		args = append(args, "--read-only")
	}
	if o.dataDir != "" {
		args = append(args, "--data-dir", o.dataDir)
	}
	return args
}
