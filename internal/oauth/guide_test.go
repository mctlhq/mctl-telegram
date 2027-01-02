package oauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

type guideStages struct {
	flowMetrics
	stages  []string
	sources []string
}

func (m *guideStages) CountConnectStage(client, stage, source string) {
	m.sources = append(m.sources, source)
	m.stages = append(m.stages, client+"/"+stage)
}

func TestGuideConsentAcrossOAuth(t *testing.T) {
	for _, mode := range []string{"confirmed", "changed", "withdrawn", "late", "expired", "untrusted"} {
		t.Run(mode, func(t *testing.T) {
			srv, mux := newEnableTestServer(t, stubLogin(false, nil))
			metrics := new(guideStages)
			srv.WithMetrics(metrics)
			now := srv.clock()
			cookie := &http.Cookie{Name: guideCookie, Value: "claude.google." + strconv.FormatInt(now.Add(29*time.Minute).UnixMilli(), 10)}
			if mode == "expired" {
				cookie.Value = "home.other." + strconv.FormatInt(now.Add(-time.Minute).UnixMilli(), 10)
			}
			if mode == "untrusted" {
				cookie.Value = "home.unbounded." + strconv.FormatInt(now.Add(time.Minute).UnixMilli(), 10)
			}
			_, challenge := pkceVerifierAndChallenge()
			q := url.Values{"response_type": {"code"}, "client_id": {"claude.ai"}, "redirect_uri": {"https://claude.ai/cb"}, "state": {"s"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
			start := *cookie
			if mode == "late" {
				start.Value = ""
			}
			rec := getWithCookie(t, mux, "/oauth/authorize?"+q.Encode(), &start)
			if rec.Code != http.StatusFound {
				t.Fatalf("authorize %d", rec.Code)
			}
			loc, err := url.Parse(rec.Header().Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			if mode == "withdrawn" {
				cookie.Value = ""
			}
			if mode == "changed" {
				cookie.Value = strings.Replace(cookie.Value, "google", "other", 1)
			}
			cb := getWithCookie(t, mux, "/oauth/telegram/callback?code=tg-auth-code&state="+url.QueryEscape(loc.Query().Get("state")), cookie)
			if cb.Code != http.StatusOK {
				t.Fatalf("callback %d", cb.Code)
			}
			if got := strings.Join(metrics.stages, ","); got != "claude/authorize,claude/identity,claude/enable_access" {
				t.Fatalf("stages %s", got)
			}
			state, client, heard, utm := readSignUpRecord(t, srv)
			if client != "claude" || heard != "" {
				t.Fatal("client or optional answer changed")
			}
			if mode != "confirmed" {
				if metrics.sources[1] != "" || metrics.sources[2] != "" {
					t.Fatal("source survived without confirmation")
				}
				if utm != "" || state != "unknown" {
					t.Fatal("attribution without matching consent")
				}
				return
			}
			if strings.Join(metrics.sources, ",") != "guide-google,guide-google,guide-google" {
				t.Fatal("bad stage source")
			}
			if state != "attributed" || utm != "guide-google" {
				t.Fatalf("missing source %s %s", state, utm)
			}
			es := extractInputValue(t, cb.Body.String(), "es")
			postForm(t, mux, "/oauth/telegram/enable_access/start", url.Values{"es": {es}, "phone": {"+14155551234"}, "heard_from": {"telegram"}})
			_, _, heard, utm = readSignUpRecord(t, srv)
			if heard != "telegram" || utm != "guide-google" {
				t.Fatal("lost independent source or answer")
			}
		})
	}
}

func TestGuideRejectsAmbiguousCookies(t *testing.T) {
	now := time.Now()
	valid := "home.unknown." + strconv.FormatInt(now.Add(time.Minute).UnixMilli(), 10)
	for _, raw := range []string{"", "wrong.google." + strings.Split(valid, ".")[2], valid + "; " + guideCookie + "=" + valid, "home.google.9999999999999"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", guideCookie+"="+raw)
		if _, _, key := guideHint(r, now); key != "" {
			t.Fatal("unexpected binding")
		}
	}
}
