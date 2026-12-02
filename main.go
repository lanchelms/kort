package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/bmhatfield/kort/app"
	"github.com/urfave/cli/v2"
)

func main() {
	if err := newKortApp().Run(os.Args); err != nil {
		log.Fatal(err)
	}
}

func newKortApp() *cli.App {
	return &cli.App{
		Name:        "kort",
		Description: "kort is the poly server for the kort app",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "listen", Value: "127.0.0.1:3000", Usage: "address to listen on"},
			&cli.StringFlag{Name: "discord-config", Usage: "Discord TOML configuration file"},
			&cli.StringFlag{Name: "public-origin", Usage: "browser-facing HTTPS origin"},
			&cli.StringFlag{Name: "db", Value: "points.db", Usage: "database file"},
		},
		Commands: []*cli.Command{
			app.AddUser(),
			app.EditPermissions(),
		},
		Action: func(c *cli.Context) error {
			var discord *app.DiscordAuth
			if path := c.String("discord-config"); path != "" {
				var err error
				discord, err = app.LoadDiscordAuth(path, c.String("public-origin"), os.Getenv("KORT_DISCORD_CLIENT_SECRET"))
				if err != nil {
					return err
				}
			}
			listener, err := net.Listen("tcp", c.String("listen"))
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(c.Context, os.Interrupt, syscall.SIGTERM)
			defer stop()
			return serveKort(ctx, listener, c.String("db"), discord)
		},
	}
}

func serveKort(ctx context.Context, listener net.Listener, dbPath string, discord ...*app.DiscordAuth) error {
	store := app.NewStore(dbPath, "users", "polys")
	defer store.Cleanup()

	if admin, err := app.StartAdminServer(dbPath, store); err != nil {
		log.Printf("Warning: live CLI user management disabled (%v)", err)
	} else {
		defer admin.Close()
	}

	router := app.NewRouter(app.NewService(store, discord...))
	server := &http.Server{Handler: router.Mux()}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()

	log.Printf("Listening on %s...", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
