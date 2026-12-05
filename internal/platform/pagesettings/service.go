package pagesettings

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

var (
	ErrPageKeyRequired     = errors.New("pagesettings: page key is required")
	ErrUnregisteredPageKey = errors.New("pagesettings: page key is not registered")
)

// Record is one page_settings row plus the fields the UI needs.
type Record struct {
	UUID          string
	PageKey       string
	Settings      []byte
	UpdatedBy     int64
	UpdatedByName string
	UpdatedAt     time.Time
}

// Store is the persistence boundary. GormStore implements it in production;
// tests use an in-memory fake.
type Store interface {
	Get(pageKey string) (Record, bool, error)
	Upsert(record Record) error
	SoftDelete(pageKey string, at time.Time) error
}

// Service validates page keys against the ownership registry and delegates
// persistence to Store. It deliberately does not import GORM or HTTP.
type Service struct {
	store    Store
	registry *Registry
	now      func() time.Time
	newUUID  func() string
}

func New(store Store, registry *Registry) *Service {
	return &Service{
		store:    store,
		registry: registry,
		now:      time.Now,
		newUUID:  randomUUID,
	}
}

func (s *Service) Get(pageKey string) (Record, bool, error) {
	return s.store.Get(strings.TrimSpace(pageKey))
}

func (s *Service) Save(pageKey string, settings []byte, userID int64, userName string) (Record, error) {
	pageKey = strings.TrimSpace(pageKey)
	if pageKey == "" {
		return Record{}, ErrPageKeyRequired
	}
	if _, ok := s.registry.OwnerOf(pageKey); !ok {
		return Record{}, ErrUnregisteredPageKey
	}
	record := Record{
		UUID:          s.newUUID(),
		PageKey:       pageKey,
		Settings:      settings,
		UpdatedBy:     userID,
		UpdatedByName: userName,
		UpdatedAt:     s.now(),
	}
	if err := s.store.Upsert(record); err != nil {
		return Record{}, err
	}
	return record, nil
}

func (s *Service) Reset(pageKey string) error {
	pageKey = strings.TrimSpace(pageKey)
	if pageKey == "" {
		return ErrPageKeyRequired
	}
	if _, ok := s.registry.OwnerOf(pageKey); !ok {
		return ErrUnregisteredPageKey
	}
	return s.store.SoftDelete(pageKey, s.now())
}

func randomUUID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}
