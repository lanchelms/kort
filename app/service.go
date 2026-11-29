package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bmhatfield/sse"
	"github.com/go-chi/chi/v5"
)

type ContextKey string

const (
	UserContextKey ContextKey = "user"
	PointStream    string     = "points"
)

type Service struct {
	store   *Store
	events  *sse.EventServer
	discord *DiscordAuth
}

func (s *Service) authenticatedUser(r *http.Request) *User {
	if len(r.Header.Values("Authorization")) != 0 {
		b, err := DecodeBearer(r.Header.Get("Authorization"))
		if err != nil || strings.HasPrefix(b.UserID, discordPrefix) {
			return nil
		}
		u, err := s.store.Users().Get(b.UserID)
		if err != nil || u.VerifyToken(b.Token) != nil {
			return nil
		}
		return u
	}
	if s.discord == nil {
		return nil
	}
	id := s.discord.verifyCookie(sessionCookie, cookieValue(r, sessionCookie))
	if id == "" {
		return nil
	}
	u, err := s.store.Users().Get(id)
	if err != nil {
		return nil
	}
	return u
}

func (s *Service) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := s.authenticatedUser(r)
		if u == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(u.ID(), discordPrefix) && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != s.discord.origin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), UserContextKey, u)))
	})
}

func (s *Service) encode(w http.ResponseWriter, v any, err error) {
	if err != nil {
		s.error(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	s.error(w, json.NewEncoder(w).Encode(v))
}

func (s *Service) decode(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Service) error(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Service) getUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "userId")
	u, err := s.store.Users().Get(id)
	s.encode(w, u, err)
}

func (s *Service) getUsers(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	log.Printf("getUsers authorized for %q (id: %s)", user.Name, user.ID())

	u, err := s.store.Users().List()
	s.encode(w, u, err)
}

func (s *Service) getPoly(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "polyId")
	t, err := s.store.Polys().Get(id)
	s.encode(w, t, err)
}

func (s *Service) newPoly(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var up NewPolyData
	err := s.decode(r, &up)
	if err != nil {
		s.error(w, err)
		return
	}

	uid := user.UserID
	if up.UserID != "" && user.Can(Create, up.UserID) {
		uid = up.UserID
	}

	t := NewPoly(up, uid)
	t, err = s.store.Polys().New(t)
	s.encode(w, Identifier{ID: t.PolyID}, err)
}

func (s *Service) deletePoly(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := chi.URLParam(r, "polyId")
	p, err := s.store.Polys().Get(id)
	if err != nil {
		s.error(w, err)
		return
	}

	if !user.Can(Delete, p.UserID) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	if err := s.store.Polys().Delete(p.PolyID); err != nil {
		s.error(w, err)
		return
	}
}

func (s *Service) getPolys(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.Polys().List()
	s.encode(w, t, err)
}

var (
	errPolyUpdateForbidden = errors.New("forbidden")
	errPointNotFound       = errors.New("point not found")
)

func (s *Service) mutatePoly(id string, user *User, mutate func(*Poly) error) (*Poly, error) {
	return s.store.Polys().Mutate(id, func(p *Poly) (*Poly, error) {
		if !user.Can(Update, p.UserID) {
			return nil, errPolyUpdateForbidden
		}
		return p, mutate(p)
	})
}

func (s *Service) pointMutationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		http.Error(w, "poly not found", http.StatusNotFound)
	case errors.Is(err, errPolyUpdateForbidden):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, errPointNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	default:
		s.error(w, err)
	}
}

func (s *Service) deletePoint(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := chi.URLParam(r, "polyId")
	offset, err := strconv.Atoi(chi.URLParam(r, "offset"))
	if err != nil {
		s.error(w, err)
		return
	}

	_, err = s.mutatePoly(id, user, func(p *Poly) error {
		if offset < 0 || offset >= len(p.Points) {
			return errPointNotFound
		}
		p.Delete(offset)
		return nil
	})
	if errors.Is(err, errPolyUpdateForbidden) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if errors.Is(err, errPointNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	s.error(w, err)
}

func (s *Service) updatePoint(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := chi.URLParam(r, "polyId")
	offset, err := strconv.Atoi(chi.URLParam(r, "offset"))
	if err != nil {
		http.Error(w, "invalid offset", http.StatusBadRequest)
		return
	}

	var pt Point
	if err := s.decode(r, &pt); err != nil {
		http.Error(w, "invalid point", http.StatusBadRequest)
		return
	}
	if pt.Biome != "" && !pt.Biome.Valid() {
		http.Error(w, "invalid biome", http.StatusBadRequest)
		return
	}

	_, err = s.mutatePoly(id, user, func(p *Poly) error {
		if !p.Update(offset, pt) {
			return errPointNotFound
		}
		return nil
	})
	if err != nil {
		s.pointMutationError(w, err)
		return
	}

	s.encode(w, pt, nil)
}

type UpdateBiomeRequest struct {
	Offsets []int `json:"offsets"`
	Biome   Biome `json:"biome"`
}

func (s *Service) updatePointsBiome(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := chi.URLParam(r, "polyId")

	var req UpdateBiomeRequest
	if err := s.decode(r, &req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if len(req.Offsets) == 0 {
		http.Error(w, "offsets required", http.StatusBadRequest)
		return
	}
	if req.Biome != "" && !req.Biome.Valid() {
		http.Error(w, "invalid biome", http.StatusBadRequest)
		return
	}

	p, err := s.mutatePoly(id, user, func(p *Poly) error {
		if !p.SetBiome(req.Offsets, req.Biome) {
			return errPointNotFound
		}
		return nil
	})
	if err != nil {
		s.pointMutationError(w, err)
		return
	}

	s.encode(w, p.Points, nil)
}

func (s *Service) addPoints(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := chi.URLParam(r, "polyId")

	var pts Points
	err := s.decode(r, &pts)
	if err != nil {
		s.error(w, err)
		return
	}

	_, err = s.mutatePoly(id, user, func(p *Poly) error {
		p.Add(pts...)
		return nil
	})
	if errors.Is(err, errPolyUpdateForbidden) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	s.error(w, err)
}

func (s *Service) pingPoint(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(UserContextKey).(*User)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var pts Points
	err := s.decode(r, &pts)
	if err != nil {
		s.error(w, err)
		return
	}

	for _, pt := range pts {
		event, err := sse.JSONEvent(EventPing, PingEvent{
			UserID: user.UserID,
			Point:  pt,
		})
		if err != nil {
			log.Printf("failed to create JSONEvent for Ping: %s", err)
		}

		if err := s.events.Broadcast(PointStream, event); err != nil {
			log.Printf("failed to broadcast: %s", err)
		}
	}

	w.WriteHeader(http.StatusOK)
}

func (s *Service) logActiveStreams(d time.Duration) {
	ticker := time.NewTicker(d)
	for range ticker.C {
		stats := s.events.Stats()

		if !stats.Empty() {
			log.Printf("%+v", stats)
		}
	}
}

func NewService(store *Store, discord ...*DiscordAuth) *Service {
	events := sse.NewEventServer()
	events.Create(PointStream)

	svc := &Service{
		store:  store,
		events: events,
	}
	if len(discord) != 0 {
		svc.discord = discord[0]
	}
	go svc.logActiveStreams(1 * time.Minute)

	return svc
}
