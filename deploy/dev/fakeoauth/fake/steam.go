package fake

import (
	"crypto/rand"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// steamRoutes answers like Steam: the browser brings back an answer, and only here
// can it be checked, once.
func steamRoutes(mux *http.ServeMux) {
	var mu sync.Mutex
	answers, names := map[string]url.Values{}, map[string]string{}

	mux.HandleFunc("GET /steam/openid/login", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		to, err := url.Parse(q.Get("openid.return_to"))
		if err != nil || q.Get("openid.mode") != "checkid_setup" || !strings.HasPrefix(q.Get("openid.return_to"), q.Get("openid.realm")) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if q.Get("login") == "" && q.Get("cancel") == "" {
			_ = form.Execute(w, map[string][]string(q))
			return
		}
		back := to.Query()
		if q.Get("cancel") != "" {
			back.Set("openid.mode", "cancel")
		} else {
			h := fnv.New32a()
			_, _ = h.Write([]byte(q.Get("login")))
			id := fmt.Sprintf("7656119%010d", h.Sum32())
			// The browser reaches this under another name than the services do.
			endpoint := "http://" + r.Host + "/steam/openid/login"
			answer := url.Values{
				"openid.ns": {"http://specs.openid.net/auth/2.0"}, "openid.mode": {"id_res"}, "openid.op_endpoint": {endpoint},
				"openid.claimed_id": {strings.TrimSuffix(endpoint, "login") + "id/" + id}, "openid.return_to": {q.Get("openid.return_to")},
				"openid.response_nonce": {rand.Text()}, "openid.signed": {"op_endpoint,claimed_id,return_to,response_nonce"}, "openid.sig": {rand.Text()},
			}
			mu.Lock()
			answers[answer.Get("openid.response_nonce")], names[id] = answer, q.Get("login")
			mu.Unlock()
			for k, v := range answer {
				back[k] = v
			}
		}
		to.RawQuery = back.Encode()
		http.Redirect(w, r, to.String(), http.StatusFound)
	})

	mux.HandleFunc("POST /steam/openid/login", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		nonce := r.PostForm.Get("openid.response_nonce")
		answer, valid := answers[nonce]
		delete(answers, nonce)
		for k := range answer {
			valid = valid && (k == "openid.mode" || r.PostForm.Get(k) == answer.Get(k))
		}
		_, _ = fmt.Fprintf(w, "ns:http://specs.openid.net/auth/2.0\nis_valid:%t\n", valid)
	})

	mux.HandleFunc("GET /steam/user", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("steamids")
		mu.Lock()
		name, ok := names[id]
		mu.Unlock()
		if r.URL.Query().Get("key") != ClientSecret {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		players := []map[string]string{}
		if ok {
			players = append(players, map[string]string{"steamid": id, "personaname": name, "avatarfull": "http://" + r.Host + "/picture.png"})
		}
		writeJSON(w, map[string]any{"response": map[string]any{"players": players}})
	})
}
