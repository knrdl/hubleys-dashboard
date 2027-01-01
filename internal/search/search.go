package search

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"hubleys/internal/authz"
	"hubleys/internal/httpclient"
	"hubleys/internal/response"
	"hubleys/internal/sysconfig"
	"hubleys/internal/user"
)

// providerTimeout bounds the upstream autocomplete request.
const providerTimeout = 10 * time.Second

// Handler returns an http.HandlerFunc for GET /search/autocomplete.
// Proxies autocomplete requests to search providers with SSRF protection:
// the autocomplete_url must match one of the user's allowed search engines.
// Responses are deliberately not cached (user decision): suggestions change
// constantly and a cached entry would serve stale results.
//
// Query parameters:
//   - autocomplete_url: the provider's autocomplete endpoint (must be allowlisted)
//   - query: the search term
//
// Returns a JSON array of suggestion strings.
func Handler(sysSrv *sysconfig.Server, httpClient *http.Client) http.HandlerFunc {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	return func(w http.ResponseWriter, r *http.Request) {
		autocompleteURL := r.URL.Query().Get("autocomplete_url")
		searchTerm := r.URL.Query().Get("query")
		if autocompleteURL == "" || searchTerm == "" {
			response.Error(w, http.StatusUnprocessableEntity, "autocomplete_url and query are required")
			return
		}

		u := user.FromContext(r.Context())
		if u == nil {
			response.Error(w, http.StatusInternalServerError, "user middleware not installed")
			return
		}

		sysCfg := sysSrv.Current()

		// SSRF protection: the autocomplete_url must match one of the
		// user's allowed search engines. The matched engine is kept — its
		// configured autocomplete parameter name is used for the upstream
		// request below.
		var engine *sysconfig.SearchEngine
		for _, e := range sysCfg.SearchEngines {
			if e.AutocompleteURL == "" {
				continue
			}
			if e.AutocompleteURL == autocompleteURL && authz.IsUserAllowed(e.Allow, e.Deny, u) {
				engine = e
				break
			}
		}
		if engine == nil {
			response.Error(w, http.StatusForbidden, "user not allowed to use specified search engine")
			return
		}

		// Build the request URL with the search term, using the engine's
		// AutocompleteParam() — the dedicated autocomplete_parameter field
		// (user decision), defaulting to "q". It is independent of the
		// search form's SearchParam(): the two endpoints are configured
		// separately.
		target, err := url.Parse(autocompleteURL)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "invalid autocomplete_url")
			return
		}
		params := target.Query()
		params.Set(engine.AutocompleteParam(), searchTerm)
		target.RawQuery = params.Encode()
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "building request")
			return
		}
		req.Header.Set("Pragma", "no-cache")
		req.Header.Set("Cache-Control", "no-cache")

		suggestions, err := httpclient.Fetch(httpClient, req, providerTimeout, func(body io.Reader) ([]string, error) {
			return parseSuggestions(body, searchTerm)
		})
		if err != nil {
			providerError(w, err)
			return
		}

		response.JSON(w, http.StatusOK, suggestions)
	}
}

// providerError maps a Fetch error to the appropriate HTTP response:
// upstream status errors → 504, transport failures → 502, decode errors → 500.
func providerError(w http.ResponseWriter, err error) {
	var statusErr *httpclient.StatusError
	var fetchErr *httpclient.FetchError
	switch {
	case errors.As(err, &statusErr):
		response.Error(w, http.StatusGatewayTimeout, fmt.Sprintf("search provider returned status %d", statusErr.Code))
	case errors.As(err, &fetchErr):
		slog.Error("search provider request failed", "err", fetchErr)
		response.Error(w, http.StatusBadGateway, "search provider unreachable")
	default:
		slog.Error("search provider response invalid", "err", err)
		response.Error(w, http.StatusInternalServerError, "invalid search provider response")
	}
}

// parseSuggestions extracts suggestion strings from the provider's response.
// Handles multiple known response formats:
//   - {"suggestions": [{"text": "..."} | "..."]}  (Bing, Brave)
//   - ["query", ["sig1", "sig2"]]                   (DuckDuckGo)
//   - [{"phrase": "..."}]                           (some providers)
//   - ["sig1", "sig2"]                              (plain string array)
//   - [any, ["sig1", "sig2"], any, any]            (Google-style, 4 elements)
func parseSuggestions(r io.Reader, searchTerm string) ([]string, error) {
	var body json.RawMessage
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return nil, fmt.Errorf("search provider response format not implemented: %w", err)
	}

	var obj struct {
		Suggestions []json.RawMessage `json:"suggestions"`
	}
	if err := json.Unmarshal(body, &obj); err == nil && obj.Suggestions != nil {
		result := make([]string, 0, len(obj.Suggestions))
		for _, s := range obj.Suggestions {
			var str string
			if err := json.Unmarshal(s, &str); err == nil {
				result = append(result, str)
				continue
			}
			var textObj struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(s, &textObj); err == nil && textObj.Text != "" {
				result = append(result, textObj.Text)
			}
		}
		return result, nil
	}

	var arr []json.RawMessage
	if err := json.Unmarshal(body, &arr); err != nil {
		return nil, fmt.Errorf("search provider response format not implemented")
	}

	if len(arr) == 2 {
		var first string
		if err := json.Unmarshal(arr[0], &first); err == nil && first == searchTerm {
			var suggestions []string
			if err := json.Unmarshal(arr[1], &suggestions); err == nil {
				return suggestions, nil
			}
		}
	}

	if len(arr) > 0 {
		var firstObj struct {
			Phrase string `json:"phrase"`
		}
		if err := json.Unmarshal(arr[0], &firstObj); err == nil && firstObj.Phrase != "" {
			result := make([]string, 0, len(arr))
			for _, item := range arr {
				var obj struct {
					Phrase string `json:"phrase"`
				}
				if err := json.Unmarshal(item, &obj); err == nil && obj.Phrase != "" {
					result = append(result, obj.Phrase)
				}
			}
			return result, nil
		}
	}

	allStrings := true
	stringResult := make([]string, 0, len(arr))
	for _, item := range arr {
		var s string
		if err := json.Unmarshal(item, &s); err != nil {
			allStrings = false
			break
		}
		stringResult = append(stringResult, s)
	}
	if allStrings && len(stringResult) > 0 {
		return stringResult, nil
	}

	if len(arr) == 4 {
		var suggestions []string
		if err := json.Unmarshal(arr[1], &suggestions); err == nil && len(suggestions) > 0 {
			return suggestions, nil
		}
	}

	return nil, fmt.Errorf("search provider response format not implemented")
}
