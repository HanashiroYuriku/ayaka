package locale_test

import (
	"context"
	"testing"

	"be-ayaka/pkg/locale"

	"github.com/stretchr/testify/assert"
)

func TestNegotiate(t *testing.T) {
	tests := map[string]string{
		"":                           "en",
		"id":                         "id",
		"id-ID,id;q=0.9,en;q=0.8":    "id",
		"en-US,en;q=0.9,id;q=0.8":    "en",
		"fr-FR,fr;q=0.9":             "en", // unsupported -> default
		"fr;q=0.9, id;q=0.5":         "id",
		"en;q=0.2, ID;q=0.7":         "id",
		"de, id;q=0.1":               "id",
		"   id-id  ; q=1 , en;q=0.5": "id",
	}
	for header, want := range tests {
		assert.Equal(t, want, locale.Negotiate(header), header)
	}
}

func TestContext(t *testing.T) {
	assert.Equal(t, "en", locale.FromContext(context.Background()))
	assert.Equal(t, "id", locale.FromContext(locale.WithContext(context.Background(), "id")))
}
