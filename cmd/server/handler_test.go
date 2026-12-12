// Copyright © 2026 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/negroni"

	"github.com/ory/x/httprouterx"
	"github.com/ory/x/logrusx"
	"github.com/ory/x/reqlog"
)

// adminRequestLogger returns the request logger of the admin server. The
// exclusion list comes from the production code, so the test fails if the
// admin health paths are no longer excluded.
func adminRequestLogger(t *testing.T) (*reqlog.Middleware, *test.Hook) {
	t.Helper()

	logger := logrusx.New("hydra/admin", "")
	hook := test.NewLocal(logger.Logger)
	logger.Logger.SetLevel(logrus.InfoLevel)

	return reqlog.NewMiddlewareFromLogger(logger, "hydra/admin").
		ExcludePaths(adminExcludedRequestLogPaths()...), hook
}

// loggedPaths returns the request paths of all entries logged at info level.
func loggedPaths(hook *test.Hook) []string {
	var paths []string
	for _, entry := range hook.AllEntries() {
		if entry.Level != logrus.InfoLevel {
			continue
		}
		if request, ok := entry.Data["http_request"].(map[string]any); ok {
			if path, ok := request["path"].(string); ok {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

// adminRequestChain builds the part of the admin server middleware chain that
// determines which paths the request logger sees. The admin server adds the
// "/admin" prefix before the logger runs, so the logger observes the prefixed
// path.
func adminRequestChain(logger *reqlog.Middleware, reached *bool) http.Handler {
	return negroni.New(
		negroni.HandlerFunc(httprouterx.TrimTrailingSlashNegroni),
		negroni.HandlerFunc(httprouterx.AddAdminPrefixIfNotPresentNegroni),
		logger,
		negroni.HandlerFunc(func(rw http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
			*reached = true
			next(rw, r)
		}),
	)
}

func TestAdminRequestLogExcludesHealthPaths(t *testing.T) {
	t.Run("case=health checks are not logged", func(t *testing.T) {
		logger, hook := adminRequestLogger(t)

		reached := false
		chain := adminRequestChain(logger, &reached)

		for _, path := range []string{"/health/alive", "/health/ready"} {
			rec := httptest.NewRecorder()
			chain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		}

		require.True(t, reached, "the request must reach the end of the chain")
		assert.Empty(t, loggedPaths(hook), "health checks must not be logged")
	})

	t.Run("case=other admin paths are still logged", func(t *testing.T) {
		logger, hook := adminRequestLogger(t)

		reached := false
		chain := adminRequestChain(logger, &reached)

		rec := httptest.NewRecorder()
		chain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/clients", nil))

		require.True(t, reached, "the request must reach the end of the chain")
		assert.Contains(t, loggedPaths(hook), "/admin/clients")
	})
}
