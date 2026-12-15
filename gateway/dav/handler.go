/*
 * Copyright (c) 2018. Abstrium SAS <team (at) pydio.com>
 * This file is part of Pydio Cells.
 *
 * Pydio Cells is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * Pydio Cells is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with Pydio Cells.  If not, see <http://www.gnu.org/licenses/>.
 *
 * The latest code can be found at <https://pydio.com>.
 */

package dav

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/net/webdav"

	"github.com/pydio/cells/v5/common"
	"github.com/pydio/cells/v5/common/auth"
	"github.com/pydio/cells/v5/common/auth/claim"
	"github.com/pydio/cells/v5/common/config/routing"
	"github.com/pydio/cells/v5/common/errors"
	"github.com/pydio/cells/v5/common/middleware"
	"github.com/pydio/cells/v5/common/nodes"
	"github.com/pydio/cells/v5/common/nodes/writevalidation"
	"github.com/pydio/cells/v5/common/proto/tree"
	"github.com/pydio/cells/v5/common/runtime"
	"github.com/pydio/cells/v5/common/telemetry/log"
	"github.com/pydio/cells/v5/common/utils/cache/gocache"
)

type ValidUser struct {
	Hash      string
	Connexion time.Time
	Claims    claim.Claims
}

type contextHeaderKey struct{}

func logRequest(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := runtime.WithServiceName(r.Context(), common.ServiceGatewayDav)
		c = context.WithValue(c, contextHeaderKey{}, r.Header)
		r = r.WithContext(c)
		log.Logger(c).Debug("-- DAV ENTER", zap.String("Method", r.Method), zap.String("path", r.URL.Path))
		handler.ServeHTTP(w, r)
	})
}

func validationRequestWithRegistry(next http.Handler, registry *writevalidation.Registry, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var operation writevalidation.Operation
		switch r.Method {
		case http.MethodPut:
			operation = writevalidation.OperationUpload
		case "MKCOL":
			operation = writevalidation.OperationCreate
		case "COPY":
			operation = writevalidation.OperationCopy
		case "MOVE":
			operation = writevalidation.OperationMove
		default:
			next.ServeHTTP(w, r)
			return
		}
		if registry.Empty() {
			next.ServeHTTP(w, r)
			return
		}

		pathForValidation := r.URL.Path
		if prefix != "" {
			pathForValidation = strings.TrimPrefix(pathForValidation, prefix)
		}
		pathForValidation, err := clearName(pathForValidation)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		destination := &tree.Node{Path: pathForValidation}
		request := writevalidation.Request{Operation: operation, Destination: destination}
		if operation == writevalidation.OperationCopy || operation == writevalidation.OperationMove {
			destinationURL, err := url.Parse(r.Header.Get("Destination"))
			if err != nil || destinationURL.Path == "" {
				http.Error(w, "invalid destination", http.StatusBadRequest)
				return
			}
			destination.Path = destinationURL.Path
			if prefix != "" {
				destination.Path = strings.TrimPrefix(destination.Path, prefix)
			}
			destination.Path, err = clearName(destination.Path)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			request.Source = &tree.Node{Path: pathForValidation}
		}
		if err := registry.Validate(r.Context(), request); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, errors.InvalidParameters) {
				status = http.StatusBadRequest
			} else if errors.Is(err, errors.StatusForbidden) {
				status = http.StatusForbidden
			}
			http.Error(w, err.Error(), status)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func patchDestinationURI(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dest := r.Header.Get("Destination"); dest != "" {
			if u, err2 := url.Parse(dest); err2 == nil {
				resolvedURI := routing.ResolvedURIFromContext(r.Context())
				u.Path = strings.TrimPrefix(u.Path, resolvedURI)
				r.Header.Set("Destination", u.String())
			}
		}
		handler.ServeHTTP(w, r)
	})
}

func newHandler(ctx context.Context, prefix string, router nodes.Handler, withBasicRealm ...string) http.Handler {

	fs := &FileSystem{
		Router: router,
		Debug:  true,
		mu:     &sync.Mutex{},
	}

	h := validationRequestWithRegistry(perUserLockHandler(ctx, fs, prefix), writevalidation.DefaultRegistry(), prefix)
	h = logRequest(h)
	h = patchDestinationURI(h)
	if len(withBasicRealm) > 0 {
		basicAuthenticator := auth.NewBasicAuthenticator(withBasicRealm[0], 10*time.Minute)
		h = basicAuthenticator.Wrap(h)
	}
	return middleware.HttpContextWrapper(ctx, h)
}

// perUserLockHandler gives each user their own lock store. Lock paths are relative to
// each user's view, so a shared store let any user lock "/" for everyone and release
// other users' locks.
func perUserLockHandler(ctx context.Context, fs webdav.FileSystem, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capLockTimeout(r)
		newDavHandler(ctx, fs, prefix, userLockSystem(r.Context())).ServeHTTP(w, r)
	})
}

var (
	userLocksPool = gocache.MustOpenNonExpirableMemory()
	userLocksMu   sync.Mutex
)

// userLockSystem returns the lock store of the context user, in the context tenant.
func userLockSystem(ctx context.Context) webdav.LockSystem {
	user := claim.UserNameFromContext(ctx)
	ka, _ := userLocksPool.Get(ctx)
	userLocksMu.Lock()
	defer userLocksMu.Unlock()
	var ls webdav.LockSystem
	if !ka.Get(user, &ls) {
		ls = NewMemLS()
		_ = ka.Set(user, ls)
	}
	return ls
}

// capLockTimeout bounds every lock to one hour, including "Infinite" or missing
// timeouts, so the client is told the real lifetime and stale locks cannot pile up.
func capLockTimeout(r *http.Request) {
	if r.Method != "LOCK" {
		return
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(r.Header.Get("Timeout"), "Second-")); err != nil || n < 0 || n > 3600 {
		r.Header.Set("Timeout", "Second-3600")
	}
}

func newDavHandler(ctx context.Context, fs webdav.FileSystem, prefix string, memLs webdav.LockSystem) *webdav.Handler {
	return &webdav.Handler{
		FileSystem: fs,
		Prefix:     prefix,
		LockSystem: memLs,
		Logger: func(r *http.Request, err error) {
			if strings.HasPrefix(path.Base(r.URL.Path), ".") {
				// Ignore dot files
				return
			}
			switch r.Method {
			case "COPY", "MOVE": // add relevant destination param when loggin an error
				dst := ""
				if u, err2 := url.Parse(r.Header.Get("Destination")); err2 == nil {
					dst = u.Path
				}
				if err == nil {
					clean := memLs.(*memLS).Delete(time.Now(), strings.TrimPrefix(r.URL.Path, "/dav"))
					if clean {
						log.Logger(ctx).Info("| - DAV END | Cleaned lock Copy or Move", zap.String("method", r.Method), zap.String("path", r.URL.Path), zap.String("destination", dst))
					} else {
						log.Logger(ctx).Debug("|- DAV END", zap.String("method", r.Method), zap.String("path", r.URL.Path), zap.String("destination", dst))
					}

				} else {
					log.Logger(ctx).Error("|- DAV END", zap.String("method", r.Method), zap.String("path", r.URL.Path), zap.String("destination", dst), zap.Error(err))
				}
			case "DELETE":
				if err != nil {
					log.Logger(ctx).Error("|- DAV END", zap.String("method", r.Method), zap.String("path", r.URL.Path), zap.Error(err))
				} else {
					clean := memLs.(*memLS).Delete(time.Now(), strings.TrimPrefix(r.URL.Path, "/dav"))
					if clean {
						log.Logger(ctx).Info("| - DAV END | Cleaned lock after DELETE", zap.String("method", r.Method), zap.String("path", r.URL.Path))
					} else {
						log.Logger(ctx).Debug("|- DAV END", zap.String("method", r.Method), zap.String("path", r.URL.Path))
					}
				}
			default:
				if err == nil || (r.Method == "PROPFIND" && err.Error() == "file does not exist") {
					log.Logger(ctx).Debug("|- DAV END", zap.String("method", r.Method), zap.String("path", r.URL.Path))
				} else {
					log.Logger(ctx).Error("|- DAV END", zap.String("method", r.Method), zap.String("path", r.URL.Path), zap.Error(err))
				}
			}
		},
	}
}
