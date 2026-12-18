package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"myopenbase/internal/app"
	"myopenbase/internal/config"
	"myopenbase/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		if err := serve(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "version":
		fmt.Println(version.Version)
	case "reset-admin":
		cfg, err := config.FromArgs(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := app.ResetAdmin(cfg); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "-h", "--help", "help":
		usage()
	default:
		if err := serve(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func serve(args []string) error {
	cfg, err := config.FromArgs(args)
	if err != nil {
		return err
	}
	application, err := app.Open(cfg)
	if err != nil {
		return err
	}
	defer application.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Printf("myOpenBase %s\n", version.Version)
	if cfg.Dev {
		fmt.Println("Open", cfg.StudioURL())
	} else {
		fmt.Println("Open https://" + cfg.StudioHost())
	}
	return application.Serve(ctx)
}

func usage() {
	fmt.Println(`myopenbase serve [--dev] [--domain example.com] [--data-dir /var/lib/myopenbase]
myopenbase reset-admin [--data-dir /var/lib/myopenbase]
myopenbase version`)
}
