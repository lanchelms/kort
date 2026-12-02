package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	argon2id "github.com/bmhatfield/kort/argon2"
	"github.com/urfave/cli/v2"
)

var ErrInvalidToken = errors.New("invalid token")

type User struct {
	UserID    string `json:"id"`
	TokenHash string `json:"-"`

	Name   string        `json:"name"`
	Rights []AccessRight `json:"rights"`

	Created time.Time `json:"created"`
}

func (u User) ID() string {
	return u.UserID
}

func (u User) WithID(id string) *User {
	u.UserID = id
	return &u
}

func (u *User) SetToken(token string) error {
	h, err := argon2id.CreateHash(token, argon2id.DefaultParams)
	if err != nil {
		return err
	}

	u.TokenHash = h
	return nil
}

func (u *User) VerifyToken(token string) error {
	m, err := argon2id.ComparePasswordAndHash(token, u.TokenHash)
	if err != nil {
		return err
	}

	if !m {
		return ErrInvalidToken
	}

	return nil
}

func (u *User) Can(right AccessRight, owner string) bool {
	// Can perform actions against
	// self-owned objects
	if owner == u.UserID {
		return true
	}

	// If granted can perform actions
	// against global objects
	for _, r := range u.Rights {
		if r == right {
			return true
		}
	}

	return false
}

func createUser(store *Store, name, token string) (*User, error) {
	u := &User{
		Name:    name,
		Created: time.Now(),
		Rights: []AccessRight{
			Create,
			Read,
		},
	}
	if err := u.SetToken(token); err != nil {
		return nil, err
	}

	return store.Users().New(u)
}

func setUserRights(store *Store, id string, rights []AccessRight) error {
	if strings.HasPrefix(id, discordPrefix) {
		return errors.New("role mappings manage Discord permissions")
	}
	u, err := store.Users().Get(id)
	if err != nil {
		return err
	}

	if rights == nil {
		rights = []AccessRight{}
	}
	u.Rights = rights

	return store.Users().Replace(u)
}

func AddUser() *cli.Command {
	return &cli.Command{
		Name:        "add-user",
		Description: "add a user",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "name", Usage: "user name", Required: true},
			&cli.StringFlag{Name: "token", Usage: "user token", Required: true},
		},
		Action: func(c *cli.Context) error {
			u, err := addUser(c.String("db"), c.String("name"), c.String("token"))
			if err != nil {
				return err
			}

			b := NewBearer(u.UserID, c.String("token"))
			_, err = fmt.Fprintf(c.App.Writer, "User %s created with ID %s - bearer: %q\n", u.Name, u.UserID, b)
			return err
		},
	}
}

func EditPermissions() *cli.Command {
	return &cli.Command{
		Name:        "edit-permissions",
		Description: "edit a user's permissions",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "id", Usage: "user ID to edit"},
			&cli.BoolFlag{Name: "create", Aliases: []string{"c"}, Value: true, Usage: "user can create any poly"},
			&cli.BoolFlag{Name: "read", Aliases: []string{"r"}, Value: true, Usage: "user can read any poly"},
			&cli.BoolFlag{Name: "update", Aliases: []string{"u"}, Usage: "user can update any poly (users can always self-update)"},
			&cli.BoolFlag{Name: "delete", Aliases: []string{"d"}, Usage: "user can delete any poly (users can always self-delete)"},
		},
		Action: func(c *cli.Context) error {
			rights := make([]AccessRight, 0)

			if c.Bool("create") {
				rights = append(rights, Create)
			}

			if c.Bool("read") {
				rights = append(rights, Read)
			}

			if c.Bool("update") {
				rights = append(rights, Update)
			}

			if c.Bool("delete") {
				rights = append(rights, Delete)
			}

			return editPermissions(c.String("db"), c.String("id"), rights)
		},
	}
}

func (s *Store) upsertDiscord(user *User) error {
	return s.Users().Upsert(user.ID(), func(previous *User) *User {
		if previous != nil {
			user.Created = previous.Created
		}
		return user
	})
}
