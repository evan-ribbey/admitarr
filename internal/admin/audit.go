package admin

import (
	"log"
	"net/http"
	"strings"
)

// Only fixed event names and outcomes reach stderr. Do not log request data,
// callback queries, identifiers, credentials, addresses or upstream errors.
func auditEvent(method, path string) string {
	if method == "GET" && path == callbackPath {
		return "sign_in"
	}
	if method != "POST" {
		return ""
	}
	switch path {
	case "/invite":
		return "invite"
	case "/provision":
		return "provision"
	case "/revoke":
		return "revoke"
	case "/prune":
		return "prune"
	case "/branding/save":
		return "branding_save"
	case "/oidc/logout":
		return "sign_out"
	case "/oidc/invalidate":
		return "sign_out_all"
	}
	return ""
}

type auditWriter struct {
	http.ResponseWriter
	status int
}

// Allow http.ResponseController to reach the underlying connection deadlines.
func (w *auditWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *auditWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *auditWriter) record(event string, oidc bool) {
	mode := "key"
	if oidc {
		mode = "oidc"
	}
	outcome := "failed"
	if w.status >= 200 && w.status < 300 {
		outcome = "success"
	}
	if event == "sign_in" && w.status == 303 && !strings.HasSuffix(w.Header().Get("Location"), "#denied") {
		outcome = "success"
	}
	log.Printf("audit component=admin mode=%s event=%s outcome=%s status=%d", mode, event, outcome, w.status)
}
