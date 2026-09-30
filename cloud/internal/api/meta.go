package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// MetaConfig is what the phone app is told about its own versions.
type MetaConfig struct {
	IOS, Android MobileRelease
}

// Meta describes the API to its clients before they sign in.
type Meta struct {
	APIVersion string     `json:"api_version" doc:"The API contract's version."`
	Mobile     MobileMeta `json:"mobile"`
}

// MobileMeta is the phone app's versions, per platform.
type MobileMeta struct {
	IOS     MobileRelease `json:"ios"`
	Android MobileRelease `json:"android"`
}

// MobileRelease is one platform's app versions.
type MobileRelease struct {
	Minimum  string `json:"minimum,omitempty" doc:"The oldest version that still works. An older app must be updated before it is used; empty means any."`
	Latest   string `json:"latest,omitempty" doc:"The newest version in the store."`
	StoreURL string `json:"store_url,omitempty" doc:"Where to update it."`
}

func (s *server) registerMeta(api huma.API) {
	huma.Register(api, operation("get-meta", http.MethodGet, "/v1/meta", "The API's version and the app versions it supports", "meta"),
		s.getMeta)
}

func (s *server) getMeta(context.Context, *struct{}) (*bodyOut[Meta], error) {
	return &bodyOut[Meta]{Body: Meta{
		APIVersion: Version,
		Mobile:     MobileMeta{IOS: s.meta.IOS, Android: s.meta.Android},
	}}, nil
}
