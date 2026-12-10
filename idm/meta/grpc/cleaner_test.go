//go:build storage || sql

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

package grpc

import (
	"context"
	"testing"

	"google.golang.org/protobuf/types/known/anypb"

	"github.com/pydio/cells/v5/common/permissions"
	"github.com/pydio/cells/v5/common/proto/idm"
	pbservice "github.com/pydio/cells/v5/common/proto/service"
	"github.com/pydio/cells/v5/common/runtime/manager"
	"github.com/pydio/cells/v5/common/storage/test"
	"github.com/pydio/cells/v5/idm/meta"
	"github.com/pydio/cells/v5/idm/meta/dao/sql"

	. "github.com/smartystreets/goconvey/convey"
)

func TestCleanBookmarksMissingUserUUID(t *testing.T) {
	Convey("Cleanup never queries bookmarks without a deleted-user UUID", t, func() {
		dao := &cleanerSearchCounter{}
		cleanBookmarks(context.Background(), dao, &idm.User{Login: "deleted"})
		So(dao.calls, ShouldEqual, 0)
	})
}

type cleanerSearchCounter struct {
	meta.DAO
	calls int
}

func (d *cleanerSearchCounter) Search(context.Context, pbservice.Enquirer) ([]*idm.UserMeta, error) {
	d.calls++
	return nil, nil
}

func TestCleanBookmarksUserIsolation(t *testing.T) {
	// Use only the disposable in-memory SQLite fixture, never configured servers.
	test.RunStorageTests(test.TemplateSQL(sql.NewDAO)[:1], t, func(ctx context.Context) {
		Convey("Deleting one user's bookmarks preserves other users on the same nodes", t, func() {
			dao, err := manager.Resolve[meta.DAO](ctx)
			So(err, ShouldBeNil)
			var retainedIDs []string
			for _, owner := range []string{"alice-id", "bob-id", "deleted-id"} {
				for _, nodeID := range []string{"node-1", "node-2", "node-3", "node-4", "node-5"} {
					saved, _, err := dao.Set(ctx, &idm.UserMeta{
						NodeUuid: nodeID, Namespace: meta.ReservedNamespaceBookmark, JsonValue: "true",
						Policies: permissions.NewResourcePoliciesBuilder().WithOwner(owner).WithSubjectRead(owner).Policies(),
					})
					So(err, ShouldBeNil)
					So(saved.Uuid, ShouldNotBeEmpty)
					if owner != "deleted-id" {
						retainedIDs = append(retainedIDs, saved.Uuid)
					}
				}
			}
			nonBookmark, _, err := dao.Set(ctx, &idm.UserMeta{
				NodeUuid: "node-1", Namespace: "usermeta-keep", JsonValue: "true",
				Policies: permissions.NewResourcePoliciesBuilder().WithOwner("deleted-id").Policies(),
			})
			So(err, ShouldBeNil)
			retainedIDs = append(retainedIDs, nonBookmark.Uuid)
			before, err := dao.Search(ctx, &pbservice.Query{})
			So(err, ShouldBeNil)
			So(before, ShouldHaveLength, 16)

			cleanBookmarks(ctx, dao, &idm.User{Uuid: "deleted-id", Login: "deleted"})

			remaining, err := dao.Search(ctx, &pbservice.Query{})
			So(err, ShouldBeNil)
			So(remaining, ShouldHaveLength, 11)
			for _, m := range remaining {
				So(retainedIDs, ShouldContain, m.Uuid)
			}
			bookmarkQuery, err := anypb.New(&idm.SearchUserMetaRequest{Namespace: meta.ReservedNamespaceBookmark})
			So(err, ShouldBeNil)
			bookmarks, err := dao.Search(ctx, &pbservice.Query{SubQueries: []*anypb.Any{bookmarkQuery}})
			So(err, ShouldBeNil)
			So(bookmarks, ShouldHaveLength, 10)
		})
	})
}
