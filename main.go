package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/bmhatfield/kort/app"
	"github.com/urfave/cli/v2"
)

func main() {
	app := &cli.App{
		Name:        "kort",
		Description: "kort is the poly server for the kort app",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "listen", Value: "127.0.0.1:3000", Usage: "address to listen on"},
			&cli.StringFlag{Name: "db", Value: "points.db", Usage: "database file"},
		},
		Commands: []*cli.Command{
			app.AddUser(),
			app.EditPermissions(),
		},
		Action: func(c *cli.Context) error {
			store := app.NewStore(c.String("db"), "users", "polys")
			defer store.Cleanup()

			if admin, err := app.StartAdminServer(c.String("db"), store); err != nil {
				log.Printf("Warning: live CLI user management disabled (%v)", err)
			} else {
				defer admin.Close()
			}

			router := app.NewRouter(app.NewService(store))
			srv := &http.Server{
				Addr:    c.String("listen"),
				Handler: router.Mux(),
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			go func() {
				<-ctx.Done()
				_ = srv.Close()
			}()

			log.Printf("Listening on %s...", srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
	}

	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
