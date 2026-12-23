package classifier

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The API's two forms of a rule, over the real store.
func TestHandlers_RuleForms(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(testStore(t), noopRecordActivity, noopRecordAudit, noopRecordAudit).
		Register(mux, func(_ string, next http.HandlerFunc) http.HandlerFunc { return next })
	do := func(method, path, body string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec.Code, rec.Body.String()
	}
	contains := func(step string, code int, body string, wantCode int, wants ...string) {
		t.Helper()
		if code != wantCode {
			t.Errorf("%s = %d %s, want %d", step, code, body, wantCode)
		}
		for _, w := range wants {
			if absent, ok := strings.CutPrefix(w, "!"); ok == strings.Contains(body, strings.TrimPrefix(w, "!")) {
				t.Errorf("%s: %q (absent: %v) in %s", step, w, ok, absent)
			}
		}
	}
	id := func(body string) string {
		_, rest, _ := strings.Cut(body, `"id":`)
		n, _, _ := strings.Cut(rest, ",")
		return n
	}
	flat := `{"name":"forms","priority":4601,"rule":[{"factPath":"role","operator":"=","value":"web"}],"ruleMatch":"any"}`
	inFlat := `"rule":[{"factPath":"role","operator":"=","value":"web"}],"ruleMatch":"any"`

	code, body := do("POST", "/api/v1/groups", flat)
	contains("a flat create", code, body, http.StatusCreated, inFlat, `"ruleTree":{"any":[`)
	path := "/api/v1/groups/" + id(body)
	code, body = do("GET", path, "")
	contains("reading it", code, body, http.StatusOK, inFlat, `"ruleTree":{"any":[`)
	// A client may send back all it read, with one form changed.
	code, body = do("PUT", path, strings.Replace(body, inFlat, strings.Replace(inFlat, `"web"`, `"db"`, 1), 1))
	contains("an echo with the flat rule changed", code, body, http.StatusOK, `"value":"db"`, `!"value":"web"`)

	code, body = do("PUT", path, `{"name":"forms","priority":4601,"ruleTree":`+redHatWebOrProxy+`}`)
	contains("a nested update", code, body, http.StatusOK, `"ruleTree":{"all":[`, `!"rule":`, `!"ruleMatch"`)
	code, body = do("PUT", path, flat)
	contains("a flat update of a nested rule", code, body, http.StatusConflict, "ruleTree")
	code, body = do("GET", path, "")
	contains("after the refusal", code, body, http.StatusOK, `"proxy"`)
	code, body = do("GET", "/api/v1/groups?all=true", "")
	contains("the list", code, body, http.StatusOK, `"proxy"`)
	code, body = do("PUT", path, `{"name":"forms","priority":4601,"ruleTree":{"all":[{"not":{"any":[]}}]}}`)
	contains("an empty combination", code, body, http.StatusBadRequest, `"fields":{"rule":"rule.all[0].not: is empty`)
	code, body = do("PUT", path, `{"name":"forms","priority":4601,"ruleTree":`+redHatWebOrProxy+`,"rule":[{"factPath":"role","operator":"=","value":"db"}]}`)
	contains("two different rules", code, body, http.StatusBadRequest, "not two different rules")
	code, body = do("PUT", path, `{"name":"forms","priority":4601,"ruleTree":null}`)
	contains("clearing it", code, body, http.StatusOK, `"ruleTree":null`, `"rule":[]`, `"ruleMatch":"all"`)
	code, body = do("PUT", path, `{"name":"forms","priority":4601,"rule":[{"factPath":"role","operator":"~","value":"("}]}`)
	contains("a pattern that does not compile", code, body, http.StatusBadRequest, "regular expression")
}
