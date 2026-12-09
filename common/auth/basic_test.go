/*
 * Copyright (c) 2019-2026. Abstrium SAS <team (at) pydio.com>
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

package auth

import (
	"testing"
	"time"

	"github.com/pydio/cells/v4/common/auth/claim"

	. "github.com/smartystreets/goconvey/convey"
)

func TestValidBasicUser(t *testing.T) {
	Convey("Cached basic users validate passwords, claim expiry and absolute cache expiry", t, func() {
		now := time.Now()

		Convey("accepts a matching password when claims have no expiry and the entry is unexpired", func() {
			entry := validBasicUser{Hash: "pw", expiresAt: now.Add(time.Minute)}
			So(entry.valid("pw", now), ShouldBeTrue)
		})

		Convey("rejects an incorrect password", func() {
			entry := validBasicUser{Hash: "pw", expiresAt: now.Add(time.Minute)}
			So(entry.valid("other", now), ShouldBeFalse)
		})

		Convey("rejects expired claims even when the password matches", func() {
			entry := validBasicUser{Hash: "pw", expiresAt: now.Add(time.Minute), Claims: claim.Claims{Expiry: now.Add(-time.Second)}}
			So(entry.valid("pw", now), ShouldBeFalse)
		})

		Convey("accepts unexpired claims when the password matches", func() {
			entry := validBasicUser{Hash: "pw", expiresAt: now.Add(time.Minute), Claims: claim.Claims{Expiry: now.Add(time.Minute)}}
			So(entry.valid("pw", now), ShouldBeTrue)
		})

		Convey("rejects a cache entry past its absolute expiry even with a correct password (no sliding window)", func() {
			entry := validBasicUser{Hash: "pw", expiresAt: now.Add(-time.Second)}
			So(entry.valid("pw", now), ShouldBeFalse)
		})
	})
}

func TestBasicAuthenticatorCache(t *testing.T) {
	Convey("BasicAuthenticator's mutex-guarded cache set/get round-trips an entry with absolute TTL expiry", t, func() {
		ba := NewBasicAuthenticator("test-realm", 50*time.Millisecond)

		claims := claim.Claims{Name: "alice"}
		ba.cacheSet("alice", "secret", claims)

		Convey("a fresh entry is readable and valid immediately", func() {
			v, ok := ba.cacheGet("alice")
			So(ok, ShouldBeTrue)
			So(v.valid("secret", time.Now()), ShouldBeTrue)
		})

		Convey("the entry stops validating once the TTL has elapsed, regardless of use in between", func() {
			v, ok := ba.cacheGet("alice")
			So(ok, ShouldBeTrue)
			So(v.valid("secret", time.Now()), ShouldBeTrue)

			time.Sleep(60 * time.Millisecond)

			v2, ok2 := ba.cacheGet("alice")
			So(ok2, ShouldBeTrue)
			So(v2.valid("secret", time.Now()), ShouldBeFalse)
		})

		Convey("an unknown user is not present in the cache", func() {
			_, ok := ba.cacheGet("bob")
			So(ok, ShouldBeFalse)
		})
	})
}
