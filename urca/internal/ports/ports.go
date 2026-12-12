package ports

import (
	"context"
	"urca/internal/domain"
)

type Tx interface {
	Get(kind, key string) (domain.Object, error)
	List(kind string) ([]domain.Object, error)
	Put(kind, key string, value domain.Object) error
	Delete(kind, key string) error
	Blob(ref string) ([]byte, error)
	PutBlob(ref string, raw []byte) error
	BlobBytes() (int64, error)
}
type Store interface {
	Update(context.Context, func(Tx) error) error
	Close() error
}
type Observation struct {
	Context            domain.Object
	Alias              string
	MaxItems           int
	Operation, Attempt string
}
type Result struct {
	Facts     domain.Object
	Raw       []byte
	Execution string
	Effects   string
}
type Provider interface {
	Qualification() Qualification
	Observe(context.Context, Observation) (Result, error)
}
type Qualification struct {
	Reference      string
	Available      bool
	Status         bool
	Modules        bool
	Effects        domain.Object
	NativeIdentity domain.Object
}
type Validator interface {
	Valid(component, definition string, value any) error
}
