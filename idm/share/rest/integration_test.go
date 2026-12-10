/*
 * Copyright (c) 2019-2021. Abstrium SAS <team (at) pydio.com>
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

package rest_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"path"
	"testing"

	"github.com/spf13/viper"

	"github.com/pydio/cells/v4/common"
	"github.com/pydio/cells/v4/common/auth"
	"github.com/pydio/cells/v4/common/broker"
	"github.com/pydio/cells/v4/common/client/grpc"
	"github.com/pydio/cells/v4/common/config/mock"
	"github.com/pydio/cells/v4/common/nodes"
	"github.com/pydio/cells/v4/common/nodes/compose"
	nodescontext "github.com/pydio/cells/v4/common/nodes/context"
	"github.com/pydio/cells/v4/common/proto/idm"
	"github.com/pydio/cells/v4/common/proto/rest"
	"github.com/pydio/cells/v4/common/proto/tree"
	"github.com/pydio/cells/v4/common/runtime"
	"github.com/pydio/cells/v4/common/server/stubs/datatest"
	"github.com/pydio/cells/v4/common/server/stubs/idmtest"
	"github.com/pydio/cells/v4/common/server/stubs/resttest"
	_ "github.com/pydio/cells/v4/common/utils/cache/gocache"
	"github.com/pydio/cells/v4/common/utils/permissions"
	grpc2 "github.com/pydio/cells/v4/data/tree/grpc"
	"github.com/pydio/cells/v4/idm/share"
	rest2 "github.com/pydio/cells/v4/idm/share/rest"

	. "github.com/smartystreets/goconvey/convey"
)

func TestMain(m *testing.M) {

	v := viper.New()
	v.SetDefault(runtime.KeyCache, "pm://")
	v.SetDefault(runtime.KeyShortCache, "pm://")
	runtime.SetRuntime(v)

	grpc2.UnitTests = true

	//_ = broker.Connect()
	nodes.UseMockStorageClientType()

	if e := mock.RegisterMockConfig(); e != nil {
		log.Fatal(e)
	}

	testData, er := idmtest.GetStartData()
	if er != nil {
		log.Fatal(er)
	}

	ds, er := datatest.NewDocStoreService()
	if er != nil {
		log.Fatal(er)
	}
	grpc.RegisterMock(common.ServiceDocStore, ds)

	if er := datatest.RegisterTreeAndDatasources(); er != nil {
		log.Fatal(er)
	}
	if er := idmtest.RegisterIdmMocksWithData(testData); er != nil {
		log.Fatal(er)
	}

	_ = broker.SubscribeCancellable(context.Background(), common.TopicIdmEvent, func(message broker.Message) error {
		msg := &idm.ChangeEvent{}
		if _, e := message.Unmarshal(msg); e == nil {
			fmt.Println(" - Received an idm.ChangeEvent!", msg)
		}
		return nil
	}, broker.WithCounterName("share"))

	m.Run()
}

func TestShareLinks(t *testing.T) {

	Convey("Test CRUD Share Link on File", t, func() {

		ctx := context.Background()
		ctx = nodescontext.WithSourcesPool(ctx, nodes.NewTestPool(ctx))
		u, e := permissions.SearchUniqueUser(ctx, "admin", "")
		So(e, ShouldBeNil)
		ctx = auth.WithImpersonate(ctx, u)

		newNode := &tree.Node{Path: "pydiods1/file.ex", Type: tree.NodeType_LEAF, Size: 24}
		nc := tree.NewNodeReceiverClient(grpc.GetClientConnFromCtx(ctx, common.ServiceTree))
		cR, e := nc.CreateNode(ctx, &tree.CreateNodeRequest{Node: newNode})
		So(e, ShouldBeNil)
		newNode = cR.GetNode()
		So(newNode.Uuid, ShouldNotBeEmpty)

		h := rest2.NewSharesHandler(ctx)
		payload := &rest.PutShareLinkRequest{
			ShareLink: &rest.ShareLink{
				Label:     "Link to File.ex",
				RootNodes: []*tree.Node{{Uuid: newNode.Uuid}},
				Permissions: []rest.ShareLinkAccessType{
					rest.ShareLinkAccessType_Download, rest.ShareLinkAccessType_Preview,
				},
			},
		}
		outputLink := &rest.ShareLink{}
		statusCode, er := resttest.RunRestfulHandler(ctx, h.PutShareLink, payload, outputLink, nil)
		So(er, ShouldBeNil)
		So(statusCode, ShouldEqual, http.StatusOK)

		// Now try to access link as the new user
		hiddenUser, e := permissions.SearchUniqueUser(context.Background(), outputLink.UserLogin, "")
		So(e, ShouldBeNil)
		So(hiddenUser.Attributes, ShouldContainKey, "hidden")
		hiddenCtx := auth.WithImpersonate(context.Background(), hiddenUser)

		ws, e := permissions.SearchUniqueWorkspace(hiddenCtx, outputLink.Uuid, "")
		So(e, ShouldBeNil)
		slugRoot := ws.GetSlug()

		// Create slug/
		hash := md5.New()
		hash.Write([]byte(newNode.Uuid))
		rand := hex.EncodeToString(hash.Sum(nil))
		rootKey := rand[0:8] + "-" + path.Base(newNode.GetPath())

		read, e := compose.PathClient(ctx).ReadNode(hiddenCtx, &tree.ReadNodeRequest{Node: &tree.Node{Path: path.Join(slugRoot, rootKey)}})
		So(e, ShouldBeNil)
		So(read, ShouldNotBeEmpty)
		t.Log("Router Accessed File from Hidden User", read.Node)

		payload2 := &rest.GetShareLinkRequest{Uuid: outputLink.Uuid}
		expected2 := &rest.ShareLink{}
		statusCode, er = resttest.RunRestfulHandler(ctx, h.GetShareLink, payload2, expected2, map[string]string{"Uuid": outputLink.Uuid})
		So(er, ShouldBeNil)
		So(statusCode, ShouldEqual, http.StatusOK)
		So(expected2.Label, ShouldEqual, outputLink.Label)

		payload3 := &rest.DeleteShareLinkRequest{Uuid: outputLink.Uuid}
		expected3 := &rest.DeleteShareLinkResponse{}
		statusCode, er = resttest.RunRestfulHandler(ctx, h.DeleteShareLink, payload3, expected3, map[string]string{"Uuid": outputLink.Uuid})
		So(er, ShouldBeNil)
		So(statusCode, ShouldEqual, http.StatusOK)

	})
}

func TestBasicMocks(t *testing.T) {
	bg := context.Background()
	Convey("Test Basic Docstore Mock", t, func() {
		sc := share.NewClient(context.Background(), nil)
		e := sc.StoreHashDocument(bg, &idm.User{Uuid: "uuid", Login: "login"}, &rest.ShareLink{
			Uuid:             "link-uuid",
			LinkHash:         "hash",
			Label:            "My Link",
			Description:      "My Description",
			PasswordRequired: false,
		})
		So(e, ShouldBeNil)
		loadLink := &rest.ShareLink{Uuid: "link-uuid"}
		e = sc.LoadHashDocumentData(bg, loadLink, []*idm.ACL{})
		So(e, ShouldBeNil)
		So(loadLink.LinkHash, ShouldEqual, "hash")
	})

	Convey("Test Index Mock", t, func() {
		cl := tree.NewNodeReceiverClient(grpc.GetClientConnFromCtx(context.TODO(), common.ServiceDataIndex_+"pydiods1"))
		resp, e := cl.CreateNode(bg, &tree.CreateNodeRequest{Node: &tree.Node{Path: "/test", Type: tree.NodeType_COLLECTION, Size: 24, Etag: "etag"}})
		So(e, ShouldBeNil)
		So(resp, ShouldNotBeNil)
		So(resp.Node.Uuid, ShouldNotBeEmpty)

		cl2 := tree.NewNodeProviderClient(grpc.GetClientConnFromCtx(context.TODO(), common.ServiceDataIndex_+"pydiods1"))
		st, e := cl2.ListNodes(bg, &tree.ListNodesRequest{Node: &tree.Node{Path: "/"}})
		So(e, ShouldBeNil)
		var nn []*tree.Node
		for {
			r, e := st.Recv()
			if e != nil {
				break
			}
			nn = append(nn, r.GetNode())
		}
		So(len(nn), ShouldBeGreaterThanOrEqualTo, 1) // Some other tests may create data at the same time
	})

	Convey("Test Tree Mock", t, func() {
		conn := grpc.GetClientConnFromCtx(context.TODO(), common.ServiceTree)
		conn2 := grpc.GetClientConnFromCtx(context.TODO(), common.ServiceMeta)
		cl := tree.NewNodeReceiverClient(conn)
		resp, e := cl.CreateNode(bg, &tree.CreateNodeRequest{Node: &tree.Node{Path: "/pydiods1/test", Type: tree.NodeType_COLLECTION, Size: 24, Etag: "etag"}})
		So(e, ShouldBeNil)
		So(resp, ShouldNotBeNil)
		So(resp.Node.Uuid, ShouldNotBeEmpty)
		clM := tree.NewNodeReceiverClient(conn2)
		clone := resp.Node.Clone()
		clone.MustSetMeta("namespace", "\"value\"")
		_, e = clM.CreateNode(bg, &tree.CreateNodeRequest{Node: clone})
		So(e, ShouldBeNil)

		cl2 := tree.NewNodeProviderClient(conn)
		st, e := cl2.ListNodes(bg, &tree.ListNodesRequest{Node: &tree.Node{Path: "/"}, Recursive: true})
		So(e, ShouldBeNil)
		var nn []*tree.Node
		var cloneRes *tree.Node
		for {
			r, e := st.Recv()
			if e != nil {
				break
			}
			if r.GetNode().GetUuid() == clone.GetUuid() {
				cloneRes = r.GetNode()
			}
			nn = append(nn, r.GetNode())
		}
		So(len(nn), ShouldBeGreaterThanOrEqualTo, 6) // All DSS Roots + New Node
		So(cloneRes, ShouldNotBeEmpty)
		So(cloneRes.HasMetaKey("namespace"), ShouldBeTrue)
	})
}

// createStandardTestUser creates (or returns existing) non-admin, non-hidden user for permission tests.
func createStandardTestUser(ctx context.Context, login string) (*idm.User, error) {
	uClient := idm.NewUserServiceClient(grpc.GetClientConnFromCtx(ctx, common.ServiceUser))
	resp, e := uClient.CreateUser(ctx, &idm.CreateUserRequest{User: &idm.User{
		Login:     login,
		Password:  "password123!",
		GroupPath: "/",
		Attributes: map[string]string{
			idm.UserAttrProfile: "standard",
		},
	}})
	if e != nil {
		return nil, e
	}
	return resp.User, nil
}

// TestGetOrCreateHiddenUserScoping verifies that looking up an existing hidden user for a link
// only ever matches users flagged with the "hidden" attribute: reusing a non-hidden account
// just because its login happens to match the link's stored UserLogin must fail instead of
// silently granting access to that account's identity.
func TestGetOrCreateHiddenUserScoping(t *testing.T) {

	Convey("GetOrCreateHiddenUser must not match a non-hidden user by login", t, func() {

		ctx := context.Background()
		admin, e := permissions.SearchUniqueUser(ctx, "admin", "")
		So(e, ShouldBeNil)
		adminCtx := auth.WithImpersonate(ctx, admin)

		bob, e := createStandardTestUser(adminCtx, "bob-not-hidden")
		So(e, ShouldBeNil)
		So(bob.Attributes, ShouldNotContainKey, idm.UserAttrHidden)

		sc := share.NewClient(adminCtx, nil)
		// Craft a link that (incorrectly, e.g. via a replayed/forged request body) points its
		// UserLogin at bob's regular, non-hidden account.
		link := &rest.ShareLink{Uuid: "some-link-uuid", UserLogin: bob.Login}
		user, e := sc.GetOrCreateHiddenUser(adminCtx, admin, link, false, "", false)
		So(user, ShouldBeNil)
		So(e, ShouldNotBeNil)

	})
}

// TestUpsertLinkEditOrdering verifies that editability is enforced BEFORE any label/description
// mutation is persisted: a non-editable caller must get an error without the workspace being
// mutated as a side effect.
func TestUpsertLinkEditOrdering(t *testing.T) {

	Convey("A non-editable caller cannot mutate the link's workspace label", t, func() {

		ctx := context.Background()
		ctx = nodescontext.WithSourcesPool(ctx, nodes.NewTestPool(ctx))
		admin, e := permissions.SearchUniqueUser(ctx, "admin", "")
		So(e, ShouldBeNil)
		adminCtx := auth.WithImpersonate(ctx, admin)

		newNode := &tree.Node{Path: "pydiods1/file-ordering.ex", Type: tree.NodeType_LEAF, Size: 24}
		nc := tree.NewNodeReceiverClient(grpc.GetClientConnFromCtx(adminCtx, common.ServiceTree))
		cR, e := nc.CreateNode(adminCtx, &tree.CreateNodeRequest{Node: newNode})
		So(e, ShouldBeNil)
		newNode = cR.GetNode()

		h := rest2.NewSharesHandler(adminCtx)
		sc := share.NewClient(adminCtx, h)

		link := &rest.ShareLink{
			Label:     "Original Label",
			RootNodes: []*tree.Node{{Uuid: newNode.Uuid}},
			Permissions: []rest.ShareLinkAccessType{
				rest.ShareLinkAccessType_Download, rest.ShareLinkAccessType_Preview,
			},
		}
		created, e := sc.UpsertLink(adminCtx, link, &rest.PutShareLinkRequest{ShareLink: link}, admin, "", sc.DefaultOptions())
		So(e, ShouldBeNil)
		So(created.Uuid, ShouldNotBeEmpty)

		eve, e := createStandardTestUser(adminCtx, "eve-not-editor")
		So(e, ShouldBeNil)
		eveCtx := auth.WithImpersonate(ctx, eve)

		edit := &rest.ShareLink{
			Uuid:      created.Uuid,
			Label:     "Hijacked Label",
			RootNodes: created.RootNodes,
			Permissions: []rest.ShareLinkAccessType{
				rest.ShareLinkAccessType_Download, rest.ShareLinkAccessType_Preview,
			},
		}
		_, e = sc.UpsertLink(eveCtx, edit, &rest.PutShareLinkRequest{ShareLink: edit}, eve, "", sc.DefaultOptions())
		So(e, ShouldNotBeNil)

		reloaded, e := sc.GetLinkWorkspace(adminCtx, created.Uuid)
		So(e, ShouldBeNil)
		So(reloaded.Label, ShouldEqual, "Original Label")

	})
}

// TestReadableLinkById verifies that a caller with no READ/WRITE policy on a link gets the
// same not-found response as a nonexistent UUID, instead of the full link payload.
func TestReadableLinkById(t *testing.T) {

	Convey("A caller with no policy on the link cannot read it", t, func() {

		ctx := context.Background()
		ctx = nodescontext.WithSourcesPool(ctx, nodes.NewTestPool(ctx))
		admin, e := permissions.SearchUniqueUser(ctx, "admin", "")
		So(e, ShouldBeNil)
		adminCtx := auth.WithImpersonate(ctx, admin)

		newNode := &tree.Node{Path: "pydiods1/file-readable.ex", Type: tree.NodeType_LEAF, Size: 24}
		nc := tree.NewNodeReceiverClient(grpc.GetClientConnFromCtx(adminCtx, common.ServiceTree))
		cR, e := nc.CreateNode(adminCtx, &tree.CreateNodeRequest{Node: newNode})
		So(e, ShouldBeNil)
		newNode = cR.GetNode()

		h := rest2.NewSharesHandler(adminCtx)
		payload := &rest.PutShareLinkRequest{
			ShareLink: &rest.ShareLink{
				Label:     "Link for Readable Test",
				RootNodes: []*tree.Node{{Uuid: newNode.Uuid}},
				Permissions: []rest.ShareLinkAccessType{
					rest.ShareLinkAccessType_Download, rest.ShareLinkAccessType_Preview,
				},
			},
		}
		outputLink := &rest.ShareLink{}
		statusCode, er := resttest.RunRestfulHandler(adminCtx, h.PutShareLink, payload, outputLink, nil)
		So(er, ShouldBeNil)
		So(statusCode, ShouldEqual, http.StatusOK)

		carl, e := createStandardTestUser(adminCtx, "carl-no-policy")
		So(e, ShouldBeNil)
		carlCtx := auth.WithImpersonate(ctx, carl)

		// Direct call to ReadableLinkById must fail.
		_, e = h.ReadableLinkById(carlCtx, outputLink.Uuid)
		So(e, ShouldNotBeNil)

		// Full handler path (used by GetShareLink) must also fail, same as a nonexistent Uuid.
		payload2 := &rest.GetShareLinkRequest{Uuid: outputLink.Uuid}
		expected2 := &rest.ShareLink{}
		statusCode2, er2 := resttest.RunRestfulHandler(carlCtx, h.GetShareLink, payload2, expected2, map[string]string{"Uuid": outputLink.Uuid})
		So(er2, ShouldNotBeNil)
		So(statusCode2, ShouldEqual, http.StatusNotFound)

		// A nonexistent Uuid and an existing-but-unreadable Uuid must produce
		// byte-identical errors: otherwise a caller can tell the two cases apart
		// even though both are reported as "not found".
		_, errMissing := h.ReadableLinkById(carlCtx, "00000000-0000-0000-0000-000000000000")
		So(errMissing, ShouldNotBeNil)
		_, errDenied := h.ReadableLinkById(carlCtx, outputLink.Uuid)
		So(errDenied, ShouldNotBeNil)
		So(errMissing.Error(), ShouldEqual, errDenied.Error())

	})
}
