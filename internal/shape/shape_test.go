package shape

import "testing"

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
