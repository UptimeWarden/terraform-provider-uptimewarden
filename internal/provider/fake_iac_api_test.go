package provider_test

// fake_iac_api_test.go — in-memory /api/v1 webhook configs, status pages,
// on-call and API tokens, following the live API's answers (checked against
// the server on 2026-11-28): bare JSON bodies (no {success,data}), the
// {"error": "..."} / {"message": "..."} error shapes, 204 on on-call PUT and
// webhook DELETE, masked credentials, a server-generated signing secret
// returned once, create treating 0 as "default" for timeout/retryCount/
// retryDelay, status page strings that "" does not clear, and API tokens
// that cannot be switched back on.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// normaliseTime renders a time the way the API does (UTC, milliseconds).
func normaliseTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

const testUserID = "01HWUSER000000000000000001"

type fakeIaC struct {
	hooks     map[string]map[string]any
	hookCreds map[string]map[string]string // id -> authToken/authPassword/secretKey
	templates map[string]map[string]map[string]any
	pages     map[string]map[string]any
	pageMons  map[string][]string
	policies  map[string]map[string]any
	schedules map[string]map[string]any
	tokens    map[string]map[string]any
	n         int
	hookPatch []map[string]any
}

func (a *fakeAPI) iac() *fakeIaC {
	if a.ic == nil {
		a.ic = &fakeIaC{
			hooks: map[string]map[string]any{}, hookCreds: map[string]map[string]string{},
			templates: map[string]map[string]map[string]any{}, pages: map[string]map[string]any{},
			pageMons: map[string][]string{}, policies: map[string]map[string]any{},
			schedules: map[string]map[string]any{}, tokens: map[string]map[string]any{},
		}
	}
	return a.ic
}

func (f *fakeIaC) id(prefix string) string {
	f.n++
	return fmt.Sprintf("01HW%s%018d", prefix, f.n)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readBody(r *http.Request) map[string]any {
	var b map[string]any
	_ = json.NewDecoder(r.Body).Decode(&b)
	if b == nil {
		b = map[string]any{}
	}
	return b
}

func (a *fakeAPI) registerIaC(mux *http.ServeMux) {
	lock := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			a.mu.Lock()
			defer a.mu.Unlock()
			h(w, r)
		}
	}
	mux.HandleFunc("POST /api/v1/webhooks/configs", lock(a.hookCreate))
	mux.HandleFunc("GET /api/v1/webhooks/configs/{id}", lock(a.hookGet))
	mux.HandleFunc("PATCH /api/v1/webhooks/configs/{id}", lock(a.hookPatch))
	mux.HandleFunc("DELETE /api/v1/webhooks/configs/{id}", lock(a.hookDelete))
	mux.HandleFunc("GET /api/v1/webhooks/configs/{id}/notification-templates", lock(a.tplList))
	mux.HandleFunc("PUT /api/v1/webhooks/configs/{id}/notification-templates/{t}", lock(a.tplPut))
	mux.HandleFunc("DELETE /api/v1/webhooks/configs/{id}/notification-templates/{t}", lock(a.tplDelete))

	mux.HandleFunc("POST /api/v1/status-pages", lock(a.pageCreate))
	mux.HandleFunc("GET /api/v1/status-pages/{id}", lock(a.pageGet))
	mux.HandleFunc("PATCH /api/v1/status-pages/{id}", lock(a.pagePatch))
	mux.HandleFunc("DELETE /api/v1/status-pages/{id}", lock(a.pageDelete))
	mux.HandleFunc("GET /api/v1/status-pages/{id}/monitors", lock(a.pageMonList))
	mux.HandleFunc("POST /api/v1/status-pages/{id}/monitors", lock(a.pageMonAdd))
	mux.HandleFunc("DELETE /api/v1/status-pages/{id}/monitors/{mid}", lock(a.pageMonRemove))

	mux.HandleFunc("GET /api/v1/on-call/policies", lock(a.listOf(func() map[string]map[string]any { return a.iac().policies })))
	mux.HandleFunc("GET /api/v1/on-call/assignable-users", lock(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, []map[string]any{
			{"publicId": "01HWUSER0000000000000000AD", "email": "Ada@Example.com", "firstName": "Ada", "lastName": nil, "hasPhone": true, "hasPush": false},
			{"publicId": "01HWUSER0000000000000000BB", "email": "bob@example.com", "firstName": nil, "lastName": nil, "hasPhone": false, "hasPush": true},
		})
	}))
	mux.HandleFunc("GET /api/v1/on-call/policies/{id}", lock(a.getOf("Policy", func() map[string]map[string]any { return a.iac().policies })))
	mux.HandleFunc("POST /api/v1/on-call/policies", lock(a.policyWrite))
	mux.HandleFunc("PUT /api/v1/on-call/policies/{id}", lock(a.policyWrite))
	mux.HandleFunc("DELETE /api/v1/on-call/policies/{id}", lock(a.deleteOf("policy", func() map[string]map[string]any { return a.iac().policies })))
	mux.HandleFunc("GET /api/v1/on-call/schedules", lock(a.listOf(func() map[string]map[string]any { return a.iac().schedules })))
	mux.HandleFunc("GET /api/v1/on-call/schedules/{id}", lock(a.getOf("Schedule", func() map[string]map[string]any { return a.iac().schedules })))
	mux.HandleFunc("POST /api/v1/on-call/schedules", lock(a.scheduleWrite))
	mux.HandleFunc("PUT /api/v1/on-call/schedules/{id}", lock(a.scheduleWrite))
	mux.HandleFunc("DELETE /api/v1/on-call/schedules/{id}", lock(a.scheduleDelete))

	mux.HandleFunc("GET /api/v1/api-tokens", lock(a.listOf(func() map[string]map[string]any { return a.iac().tokens })))
	mux.HandleFunc("GET /api/v1/api-tokens/{id}", lock(a.getOf("Token", func() map[string]map[string]any { return a.iac().tokens })))
	mux.HandleFunc("POST /api/v1/api-tokens", lock(a.tokenCreate))
	mux.HandleFunc("PATCH /api/v1/api-tokens/{id}", lock(a.tokenPatch))
	mux.HandleFunc("DELETE /api/v1/api-tokens/{id}", lock(a.deleteOf("Token", func() map[string]map[string]any { return a.iac().tokens })))
}

func (a *fakeAPI) listOf(rows func() map[string]map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		for _, v := range rows() {
			out = append(out, v)
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["publicId"].(string) < out[j]["publicId"].(string) })
		writeJSON(w, 200, out)
	}
}

// getOf is the single GET: the row, or 404 when it is not the caller's.
func (a *fakeAPI) getOf(what string, rows func() map[string]map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		row, ok := rows()[r.PathValue("id")]
		if !ok {
			writeJSON(w, 404, map[string]any{"message": what + " not found"})
			return
		}
		writeJSON(w, 200, row)
	}
}

func (a *fakeAPI) deleteOf(what string, rows func() map[string]map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, ok := rows()[id]; !ok {
			writeJSON(w, 404, map[string]any{"message": what + " not found"})
			return
		}
		delete(rows(), id)
		w.WriteHeader(204)
	}
}

// ---------------------------------------------------------------- webhooks

var hookStrings = []string{"description", "authMethod", "authUsername", "quietHoursStart", "quietHoursEnd", "quietHoursTimezone"}

func (a *fakeAPI) hookView(id string, secret string) map[string]any {
	f := a.iac()
	out := map[string]any{}
	for k, v := range f.hooks[id] {
		out[k] = v
	}
	for _, c := range []struct{ key, has string }{{"authToken", "hasAuthToken"}, {"authPassword", "hasAuthPassword"}, {"secretKey", "hasSecretKey"}} {
		if f.hookCreds[id][c.key] != "" {
			out[c.key], out[c.has] = "*****", true
		} else {
			out[c.key], out[c.has] = nil, false
		}
	}
	if secret != "" {
		out["secret"] = secret
	}
	// As the live API: secret-looking header values come back masked.
	if hs, ok := out["headers"].(map[string]any); ok {
		masked := map[string]any{}
		for k, v := range hs {
			n := strings.ToLower(k)
			if n == "authorization" || strings.Contains(n, "key") || strings.Contains(n, "token") || strings.Contains(n, "secret") {
				v = "*****"
			}
			masked[k] = v
		}
		out["headers"] = masked
	}
	if strings.HasPrefix(out["url"].(string), "http://") {
		out["warnings"] = []string{"This address uses plain http."}
	}
	return out
}

func (a *fakeAPI) hookCreate(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	b := readBody(r)
	if b["name"] == nil || b["url"] == nil || b["typeId"] == nil {
		writeJSON(w, 400, map[string]any{"error": "Validation failed", "details": "name, url and typeId are required"})
		return
	}
	id := f.id("HOOK")
	h := map[string]any{
		"publicId": id, "typeId": b["typeId"], "name": b["name"], "url": b["url"], "description": nil,
		"httpMethod": "POST", "authMethod": nil, "authUsername": nil, "headers": map[string]any{}, "messageFormat": "json",
		"timeout": 30.0, "retryCount": 3.0, "retryDelay": 5.0, "enabledAlertTypes": []any{}, "enabledMonitorTypes": []any{},
		"quietHoursEnabled": false, "quietHoursStart": nil, "quietHoursEnd": nil, "quietHoursTimezone": "UTC",
		"isActive": true, "createdAt": "2026-11-28T10:00:00.000Z",
	}
	creds := map[string]string{}
	for k, v := range b {
		switch k {
		case "authToken", "authPassword", "secretKey":
			creds[k], _ = v.(string)
		case "timeout":
			if n, _ := v.(float64); n != 0 { // timeout 0 = default (1-300 accepted)
				h[k] = n
			}
		case "retryCount", "retryDelay": // an explicit 0 is kept, as the live API
			h[k] = v
		default:
			h[k] = v
		}
	}
	secret := ""
	if creds["secretKey"] == "" {
		secret = "generated-" + id[len(id)-4:]
		creds["secretKey"] = secret
	}
	f.hooks[id], f.hookCreds[id] = h, creds
	writeJSON(w, 201, a.hookView(id, secret))
}

func (a *fakeAPI) hookGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := a.iac().hooks[id]; !ok {
		writeJSON(w, 404, map[string]any{"error": "Webhook configuration not found"})
		return
	}
	writeJSON(w, 200, a.hookView(id, ""))
}

func (a *fakeAPI) hookPatch(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	h, ok := f.hooks[id]
	if !ok {
		writeJSON(w, 404, map[string]any{"error": "Webhook configuration not found"})
		return
	}
	b := readBody(r)
	f.hookPatch = append(f.hookPatch, b)
	secret := ""
	for k, v := range b {
		switch k {
		case "authToken", "authPassword", "secretKey":
			s, _ := v.(string)
			if v != nil && s != "*****" {
				f.hookCreds[id][k] = s
			}
		case "rotateSecret":
			if v == true {
				secret = "rotated-" + fmt.Sprint(len(f.hookPatch))
			}
		case "messageFormat", "quietHoursTimezone":
			// As the live API: "" resets to the column default.
			if s, _ := v.(string); s == "" && v != nil {
				h[k] = map[string]any{"messageFormat": "json", "quietHoursTimezone": "UTC"}[k]
			} else if v != nil {
				h[k] = v
			}
		case "description", "authMethod", "quietHoursStart", "quietHoursEnd":
			// "" clears (stored NULL).
			if s, _ := v.(string); s == "" && v != nil {
				h[k] = nil
			} else if v != nil {
				h[k] = v
			}
		default:
			if v != nil {
				h[k] = v
			}
		}
	}
	if secret != "" {
		f.hookCreds[id]["secretKey"] = secret
	}
	writeJSON(w, 200, a.hookView(id, secret))
}

func (a *fakeAPI) hookDelete(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	if _, ok := f.hooks[id]; !ok {
		writeJSON(w, 404, map[string]any{"error": "Webhook configuration not found"})
		return
	}
	delete(f.hooks, id)
	delete(f.templates, id)
	w.WriteHeader(204)
}

func (a *fakeAPI) tplList(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, t := range a.iac().templates[r.PathValue("id")] {
		out = append(out, t)
	}
	writeJSON(w, 200, out)
}

func (a *fakeAPI) tplPut(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id, typ := r.PathValue("id"), r.PathValue("t")
	b := readBody(r)
	format, _ := b["format"].(string)
	if format == "" {
		format = "json"
	}
	if f.templates[id] == nil {
		f.templates[id] = map[string]map[string]any{}
	}
	t := map[string]any{"alarmType": typ, "templateContent": b["templateContent"], "format": format}
	f.templates[id][typ] = t
	writeJSON(w, 200, t)
}

func (a *fakeAPI) tplDelete(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id, typ := r.PathValue("id"), r.PathValue("t")
	if _, ok := f.templates[id][typ]; !ok {
		writeJSON(w, 404, map[string]any{"error": "Template not found"})
		return
	}
	delete(f.templates[id], typ)
	w.WriteHeader(204)
}

// ------------------------------------------------------------ status pages

func (a *fakeAPI) pageCreate(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	b := readBody(r)
	if b["name"] == nil || b["title"] == nil {
		writeJSON(w, 400, map[string]any{"error": "Name is required"})
		return
	}
	id := f.id("PAGE")
	p := map[string]any{
		"publicId": id, "slug": strings.ReplaceAll(strings.ToLower(b["name"].(string)), " ", "-"), "domain": nil,
		"domainVerificationStatus": "unconfigured", "description": nil, "logoUrl": nil, "faviconUrl": nil,
		"theme": map[string]any{"primaryColor": "#E5A524", "darkMode": false}, "isPublic": true, "allowSubscriptions": true,
		"showHistory": true, "historyDays": 30.0, "showResponseTime": true, "showUptime": true, "customMetaTags": []any{},
		"customHtml": nil, "hidePoweredBy": false, "autoIncidents": "outages", "autoIncidentMinMinutes": 5.0,
		"passwordProtected": false, "createdAt": "2026-11-28T10:00:00.000Z",
	}
	a.applyPage(p, b, true)
	f.pages[id] = p
	writeJSON(w, 201, p)
}

func (a *fakeAPI) applyPage(p, b map[string]any, create bool) {
	for k, v := range b {
		switch k {
		case "password":
			s, _ := v.(string)
			p["passwordProtected"] = s != ""
		case "description", "logoUrl", "faviconUrl", "customHtml":
			// "" clears these (stored NULL), as the live API.
			if s, _ := v.(string); s == "" {
				p[k] = nil
			} else {
				p[k] = s
			}
		case "domain":
			if s, _ := v.(string); s == "" {
				p[k] = nil
			} else {
				p[k] = s
			}
		default:
			if v != nil {
				p[k] = v
			}
		}
	}
}

func (a *fakeAPI) pageGet(w http.ResponseWriter, r *http.Request) {
	p, ok := a.iac().pages[r.PathValue("id")]
	if !ok {
		writeJSON(w, 404, map[string]any{"error": "Status page not found"})
		return
	}
	writeJSON(w, 200, p)
}

func (a *fakeAPI) pagePatch(w http.ResponseWriter, r *http.Request) {
	p, ok := a.iac().pages[r.PathValue("id")]
	if !ok {
		writeJSON(w, 404, map[string]any{"error": "Status page not found"})
		return
	}
	a.applyPage(p, readBody(r), false)
	writeJSON(w, 200, p)
}

func (a *fakeAPI) pageDelete(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	if _, ok := f.pages[id]; !ok {
		writeJSON(w, 404, map[string]any{"error": "Status page not found"})
		return
	}
	delete(f.pages, id)
	delete(f.pageMons, id)
	writeJSON(w, 200, map[string]any{"message": "Status page deleted successfully"})
}

func (a *fakeAPI) pageMonList(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, m := range a.iac().pageMons[r.PathValue("id")] {
		out = append(out, map[string]any{"monitorPublicId": m, "displayOrder": 0})
	}
	writeJSON(w, 200, out)
}

func (a *fakeAPI) pageMonAdd(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	mid, _ := readBody(r)["monitorId"].(string)
	if _, ok := a.monitors[mid]; !ok {
		writeJSON(w, 404, map[string]any{"error": "Monitor not found"})
		return
	}
	for _, m := range f.pageMons[id] {
		if m == mid {
			writeJSON(w, 201, map[string]any{"monitorPublicId": mid})
			return
		}
	}
	f.pageMons[id] = append(f.pageMons[id], mid)
	writeJSON(w, 201, map[string]any{"monitorPublicId": mid})
}

func (a *fakeAPI) pageMonRemove(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id, mid := r.PathValue("id"), r.PathValue("mid")
	for i, m := range f.pageMons[id] {
		if m == mid {
			f.pageMons[id] = append(f.pageMons[id][:i], f.pageMons[id][i+1:]...)
			writeJSON(w, 200, map[string]any{"message": "Monitor removed from status page"})
			return
		}
	}
	writeJSON(w, 404, map[string]any{"error": "Monitor not found in status page"})
}

// ----------------------------------------------------------------- on-call

func (a *fakeAPI) policyWrite(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	b := readBody(r)
	if id != "" {
		if _, ok := f.policies[id]; !ok {
			writeJSON(w, 404, map[string]any{"message": "policy not found"})
			return
		}
	}
	steps, _ := b["steps"].([]any)
	if len(steps) == 0 {
		writeJSON(w, 400, map[string]any{"message": "at least one step is required"})
		return
	}
	for _, s := range steps {
		st := s.(map[string]any)
		if _, bad := st["targetId"]; bad {
			writeJSON(w, 400, map[string]any{"message": "targetId is an internal id; the API takes public ids (targetPublicId)"})
			return
		}
		if st["targetType"] == "schedule" {
			if _, ok := f.schedules[st["targetPublicId"].(string)]; !ok {
				writeJSON(w, 403, map[string]any{"message": "target is not assignable"})
				return
			}
		}
		if st["channelMinSev"] == nil {
			st["channelMinSev"] = nil
		}
		st["createdAt"] = "2026-11-28T10:00:00.000Z"
	}
	p := map[string]any{"name": b["name"], "repeatCount": b["repeatCount"], "steps": steps, "canAssignToMonitor": true}
	if id == "" {
		id = f.id("POLI")
		p["publicId"] = id
		f.policies[id] = p
		writeJSON(w, 201, p)
		return
	}
	p["publicId"] = id
	f.policies[id] = p
	w.WriteHeader(204)
}

func (a *fakeAPI) scheduleWrite(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	b := readBody(r)
	if id != "" {
		if _, ok := f.schedules[id]; !ok {
			writeJSON(w, 404, map[string]any{"message": "schedule not found"})
			return
		}
	}
	tz, _ := b["timezone"].(string)
	if tz == "" {
		tz = "UTC"
	}
	members, _ := b["members"].([]any)
	if members == nil {
		members = []any{}
	}
	s := map[string]any{"name": b["name"], "timezone": tz, "members": members, "createdAt": "2026-11-28T10:00:00.000Z"}
	if id == "" {
		id = f.id("SCHE")
		s["publicId"] = id
		f.schedules[id] = s
		writeJSON(w, 201, s)
		return
	}
	s["publicId"] = id
	f.schedules[id] = s
	w.WriteHeader(204)
}

func (a *fakeAPI) scheduleDelete(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	id := r.PathValue("id")
	if _, ok := f.schedules[id]; !ok {
		writeJSON(w, 404, map[string]any{"message": "schedule not found"})
		return
	}
	for _, p := range f.policies {
		for _, s := range p["steps"].([]any) {
			if s.(map[string]any)["targetPublicId"] == id {
				writeJSON(w, 409, map[string]any{"message": "schedule is paged by an escalation policy"})
				return
			}
		}
	}
	delete(f.schedules, id)
	w.WriteHeader(204)
}

// -------------------------------------------------------------- API tokens

// callerScopes are the permissions of the provider's (fake) token.
var callerScopes = map[string]bool{"monitors:read": true, "incidents:read": true, "api_tokens:read": true, "api_tokens:write": true}

func (a *fakeAPI) tokenCreate(w http.ResponseWriter, r *http.Request) {
	f := a.iac()
	b := readBody(r)
	perms := []any{}
	if p, ok := b["permissions"].([]any); ok {
		perms = p
	}
	for _, p := range perms {
		if !callerScopes[p.(string)] {
			writeJSON(w, 403, map[string]any{"message": "A token can grant only permissions it has itself: " + p.(string)})
			return
		}
	}
	id := f.id("TOKN")
	var expires any
	if e, ok := b["expiresAt"].(string); ok && e != "" {
		expires = normaliseTime(e)
	}
	t := map[string]any{
		"publicId": id, "name": b["name"], "prefix": "uptw_" + id[len(id)-6:], "permissions": perms,
		"expiresAt": expires, "isActive": true, "lastUsedAt": nil, "createdAt": "2026-11-28T10:00:00.000Z",
	}
	f.tokens[id] = t
	writeJSON(w, 201, map[string]any{"token": t, "plainToken": "uptw_secret_" + id, "message": "Token created successfully."})
}

func (a *fakeAPI) tokenPatch(w http.ResponseWriter, r *http.Request) {
	t, ok := a.iac().tokens[r.PathValue("id")]
	if !ok {
		writeJSON(w, 404, map[string]any{"message": "Token not found"})
		return
	}
	b := readBody(r)
	if b["isActive"] == true {
		writeJSON(w, 400, map[string]any{"message": "A token that was turned off cannot be turned back on. Create a new token instead."})
		return
	}
	for k, v := range b {
		t[k] = v
	}
	writeJSON(w, 200, t)
}
