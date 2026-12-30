package shape

import (
	"math/rand/v2"
	"testing"
)

func TestOf(t *testing.T) {
	cases := map[string]string{
		"GET /users/42":                       "GET /users/{id}",
		"GET /users/{user_id}":                "GET /users/{user_id}",
		"GET":                                 "GET",
		"GET /v1/models":                      "GET /v1/models",
		"GET /api/v2/orders/9f86d081884c7d65": "GET /api/v2/orders/{id}",
		"POST /files/3fa85f64-5717-4562-b3fc-2c963f66afa6/parts/7": "POST /files/{id}/parts/{id}",
		"SELECT shop.orders":           "SELECT shop.orders",
		"oauth2 callback":              "oauth2 callback",
		"session aZ3kP9qLm2Xw8RtY5vB1": "session {id}",
		"HTTP GET":                     "HTTP GET",
		"cache.get user:1234":          "cache.get user:{id}",
		"h2 GET":                       "h2 GET",
		"OAuth2LoginHandler":           "OAuth2LoginHandler",
	}
	for in, want := range cases {
		if got := Of(in); got != want {
			t.Errorf("Of(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLooksLikeID(t *testing.T) {
	for _, w := range []string{"users", "v1", "oauth2", "s3", "md5", "abcdef12"[:6]} {
		if LooksLikeID(w) {
			t.Errorf("%q should not look like an ID", w)
		}
	}
	for _, id := range []string{"42", "0", "9f86d081", "a1b2c3d4e5f6a7b8c9"} {
		if !LooksLikeID(id) {
			t.Errorf("%q should look like an ID", id)
		}
	}
}

// Three spans with names like these once failed a build, although none has an ID.
func TestNamesFromCodeAreNoIDs(t *testing.T) {
	for _, w := range []string{
		"OAuth2LoginHandler", "OAuth2AuthorizationRequestRedirectFilter", "getCustomerByIdV2", "processOrderV2Handler",
		"Sha256PasswordHasher", "Base64ImageDecoder", "Rfc3339TimestampParser", "x509CertificateLoader", "publishToKafkaTopicV2",
	} {
		if LooksLikeID(w) {
			t.Errorf("%q should not look like an ID", w)
		}
	}
	for _, id := range []string{"01ARZ3NDEKTSV4RRFFQ69G5FAV", "0ujtsYcgvSTl8PAuAdqWYSMnLOv", "cjld2cjxh0000qzrmn831i7rn", "aZ3kP9qLm2Xw8RtY5vB1"} {
		if !LooksLikeID(id) {
			t.Errorf("%q should look like an ID", id)
		}
	}
}

// A single random ID can look like a name from code. Five of them must still be enough for a finding, which needs three.
func TestRandomIDsAreStillFound(t *testing.T) {
	const base36, base62 = "0123456789abcdefghijklmnopqrstuvwxyz", "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	r := rand.New(rand.NewPCG(1, 2))
	for _, c := range []struct {
		alphabet string
		length   int
	}{{base62, 16}, {base62, 22}, {base62, 27}, {base36, 16}, {base36, 25}} {
		missed := 0
		for range 2000 {
			seen := 0
			for range 5 {
				id := make([]byte, c.length)
				for i := range id {
					id[i] = c.alphabet[r.IntN(len(c.alphabet))]
				}
				if LooksLikeID(string(id)) {
					seen++
				}
			}
			if seen < 3 {
				missed++
			}
		}
		if missed > 40 { // 2 in 100
			t.Errorf("%d letters and digits, %d long: five IDs gave no finding %d times out of 2000", len(c.alphabet), c.length, missed)
		}
	}
}
