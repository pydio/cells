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

// Package rest implements all the share logic for Cells and Links.
//
// It is a high-level service using many other services for crud-ing shares through the REST API.
package rest

import (
	"context"
	"fmt"
	"slices"

	restful "github.com/emicklei/go-restful/v3"
	"go.uber.org/zap"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/pydio/cells/v5/common"
	"github.com/pydio/cells/v5/common/auth/claim"
	"github.com/pydio/cells/v5/common/client/grpc"
	"github.com/pydio/cells/v5/common/errors"
	"github.com/pydio/cells/v5/common/permissions"
	"github.com/pydio/cells/v5/common/proto/idm"
	"github.com/pydio/cells/v5/common/proto/rest"
	service2 "github.com/pydio/cells/v5/common/proto/service"
	"github.com/pydio/cells/v5/common/service/resources"
	"github.com/pydio/cells/v5/common/telemetry/log"
	"github.com/pydio/cells/v5/idm/share"
)

// SharesHandler implements handler methods for the share REST service.
type SharesHandler struct {
	sc *share.Client
	resources.ResourceProviderHandler
}

// NewSharesHandler simply creates a new SharesHandler.
func NewSharesHandler() *SharesHandler {
	h := new(SharesHandler)
	h.sc = share.NewClient(h)
	h.ServiceName = common.ServiceWorkspace
	h.ResourceName = "rooms"
	//h.PoliciesLoader = h.loadPoliciesForResource
	return h
}

// SwaggerTags list the names of the service tags declared in the swagger json implemented by this service.
func (h *SharesHandler) SwaggerTags() []string {
	return []string{"ShareService"}
}

// Filter returns a function to filter the swagger path.
func (h *SharesHandler) Filter() func(string) string {
	return nil
}

func (h *SharesHandler) GetShareClient() *share.Client {
	return h.sc
}

func (h *SharesHandler) IdmUserFromClaims(ctx context.Context) (*idm.User, error) {
	claims, ok := claim.FromContext(ctx)
	if !ok || claims.Subject == "" {
		return nil, errors.WithMessage(errors.InvalidIDToken, "missing subject on claims")
	}
	u, e := permissions.SearchUniqueUser(ctx, "", claims.Subject)
	if e != nil {
		return nil, errors.WithMessage(errors.ContextUserNotFound, e.Error())
	}
	return u, nil
}

// isSharedProfileUser reports whether the current caller authenticates with profile "shared":
// public/password-protected link visitors (hidden users) and external users invited to a cell.
// These accounts must never be allowed to mint new shares (PutCell / PutShareLink): the only
// pre-existing guard was a UI-only action ACL that the handlers never read.
func isSharedProfileUser(ctx context.Context) bool {
	claims, ok := claim.FromContext(ctx)
	return ok && claims.Profile == common.PydioProfileShared
}

// PutCell creates or updates a shared room (a.k.a a Cell) via REST API.
func (h *SharesHandler) PutCell(req *restful.Request, rsp *restful.Response) error {

	ctx := req.Request.Context()
	var shareRequest rest.PutCellRequest
	if err := req.ReadEntity(&shareRequest); err != nil {
		return err
	}
	log.Logger(ctx).Debug("Received Share.Cell API request", zap.Any("input", &shareRequest))

	if isSharedProfileUser(ctx) {
		return errors.WithStack(errors.ShareVisitorForbidden)
	}

	ownerUser, er := h.IdmUserFromClaims(ctx)
	if er != nil {
		return er
	}

	if err := h.docStoreStatus(ctx); err != nil {
		return er
	}

	// Init Root Nodes and check permissions
	hasReadonly, err := h.sc.ParseRootNodes(ctx, shareRequest.Room, shareRequest.CreateEmptyRoot)
	if err != nil {
		return er
	}

	// Detect if one root has an access set via policy
	parentPol, e := h.sc.DetectInheritedPolicy(ctx, shareRequest.Room.RootNodes, nil)
	if e != nil {
		return e
	}

	if e = h.sc.CheckCellOptionsAgainstConfigs(ctx, shareRequest.Room); e != nil {
		return e
	}

	if output, err := h.sc.UpsertCell(ctx, shareRequest.Room, ownerUser, hasReadonly, parentPol); err != nil {
		return err
	} else {
		return rsp.WriteEntity(output)
	}

}

// GetCell simply retrieves a shared room from its UUID.
func (h *SharesHandler) GetCell(req *restful.Request, rsp *restful.Response) error {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")

	workspace, err := h.sc.GetCellWorkspace(ctx, id)
	if err != nil {
		return err
	}

	// Enforce READ access: return CellNotFound to avoid leaking existence
	if !h.MatchPolicies(ctx, id, workspace.Policies, service2.ResourcePolicyAction_READ) {
		return errors.WithStack(errors.CellNotFound)
	}

	acl, err := permissions.AccessListFromContextClaims(ctx)
	if err != nil {
		return err
	}

	if output, err := h.sc.WorkspaceToCellObject(ctx, workspace, acl); err != nil {
		return err
	} else {
		return rsp.WriteEntity(output)
	}

}

// DeleteCell loads the workspace and its root nodes and eventually removes room root totally.
func (h *SharesHandler) DeleteCell(req *restful.Request, rsp *restful.Response) error {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")
	if err := h.sc.DeleteCell(ctx, id, ""); err != nil {
		return err
	} else {
		return rsp.WriteEntity(&rest.DeleteCellResponse{Success: true})
	}

}

// PutShareLink creates or updates a link to a shared item.
func (h *SharesHandler) PutShareLink(req *restful.Request, rsp *restful.Response) error {

	ctx := req.Request.Context()

	var putRequest rest.PutShareLinkRequest
	if err := req.ReadEntity(&putRequest); err != nil {
		return err
	}

	newLink, er := h.PutOrUpdateShareLink(ctx, putRequest.GetShareLink(), &putRequest)
	if er != nil {
		return er
	}
	return rsp.WriteEntity(newLink)

}

// GetShareLink loads link information.
func (h *SharesHandler) GetShareLink(req *restful.Request, rsp *restful.Response) error {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")

	output, err := h.ReadableLinkById(ctx, id)
	if err != nil {
		return err
	}
	return rsp.WriteEntity(output)

}

// ReadableLinkById loads a link and enforces READ access on it. It returns WorkspaceNotFound
// otherwise, to avoid leaking the link existence.
func (h *SharesHandler) ReadableLinkById(ctx context.Context, id string) (*rest.ShareLink, error) {
	output, err := h.sc.LinkById(ctx, id)
	if err != nil {
		return nil, err
	}
	// A link visitor (profile "shared") must not read the share record of the link it came through:
	// only the owner's share dialog calls this endpoint. The visitor otherwise holds READ via its own
	// "subject:<hidden user>" policy, so this check must run before the generic policy match below.
	if claims, ok := claim.FromContext(ctx); ok && claims.Profile == common.PydioProfileShared && claims.Subject == output.UserUuid {
		return nil, errors.WithStack(errors.WorkspaceNotFound)
	}
	if !h.MatchPolicies(ctx, id, output.Policies, service2.ResourcePolicyAction_READ) {
		// WRITE implies READ (link policies give admins WRITE only), unless READ is explicitly denied
		readDenied := slices.ContainsFunc(output.Policies, func(p *service2.ResourcePolicy) bool {
			return p.Action == service2.ResourcePolicyAction_READ && p.Effect == service2.ResourcePolicy_deny
		})
		if readDenied || !h.MatchPolicies(ctx, id, output.Policies, service2.ResourcePolicyAction_WRITE) {
			return nil, errors.WithStack(errors.WorkspaceNotFound)
		}
	}
	return output, nil
}

// DeleteShareLink deletes a link information.
func (h *SharesHandler) DeleteShareLink(req *restful.Request, rsp *restful.Response) error {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")

	if err := h.docStoreStatus(ctx); err != nil {
		return err
	}

	if err := h.sc.DeleteLink(ctx, id); err != nil {
		return err
	}

	log.Auditer(ctx).Info(
		fmt.Sprintf("Removed share link [%s]", id),
		log.GetAuditId(common.AuditLinkUpdate),
		zap.String(common.KeyLinkUuid, id),
		zap.String(common.KeyWorkspaceUuid, id),
	)

	return rsp.WriteEntity(&rest.DeleteShareLinkResponse{
		Success: true,
	})

}

// UpdateSharePolicies updates policies associated to the underlying workspace
func (h *SharesHandler) UpdateSharePolicies(req *restful.Request, rsp *restful.Response) error {
	var input rest.UpdateSharePoliciesRequest
	if e := req.ReadEntity(&input); e != nil {
		return e
	}
	ctx := req.Request.Context()
	if err := h.docStoreStatus(ctx); err != nil {
		return err
	}
	cli := idm.NewWorkspaceServiceClient(grpc.ResolveConn(ctx, common.ServiceWorkspaceGRPC))
	ws, err := permissions.SearchUniqueWorkspace(ctx, input.Uuid, "")
	if err != nil {
		return err
	}
	if ws.Scope != idm.WorkspaceScope_LINK && ws.Scope != idm.WorkspaceScope_ROOM {
		return errors.WithStack(errors.ShareWrongType)
	}
	if !h.MatchPolicies(ctx, ws.UUID, ws.Policies, service2.ResourcePolicyAction_WRITE) {
		return errors.WithStack(errors.ShareNotEditable)
	}

	ws.Policies = input.Policies
	resp, e := cli.CreateWorkspace(ctx, &idm.CreateWorkspaceRequest{Workspace: ws})
	if e != nil {
		return e
	}

	log.Logger(ctx).Info("Updated policies for share", zap.String("uuid", input.Uuid))
	log.Auditer(ctx).Info("Updated policies for share", ws.ZapUuid())
	response := &rest.UpdateSharePoliciesResponse{
		Success:                 true,
		Policies:                resp.Workspace.Policies,
		PoliciesContextEditable: h.IsContextEditable(ctx, ws.UUID, ws.Policies),
	}
	return rsp.WriteEntity(response)

}

func (h *SharesHandler) PutOrUpdateShareLink(ctx context.Context, link *rest.ShareLink, linkOptions share.LinkOptioner) (*rest.ShareLink, error) {

	if isSharedProfileUser(ctx) {
		return nil, errors.WithStack(errors.ShareVisitorForbidden)
	}

	if err := h.docStoreStatus(ctx); err != nil {
		return nil, err
	}

	rootWorkspaces, files, folders, e := h.sc.CheckLinkRootNodes(ctx, link)
	if e != nil {
		return nil, e
	}
	parentPolicy, e := h.sc.DetectInheritedPolicy(ctx, link.RootNodes, rootWorkspaces)
	if e != nil {
		return nil, e
	}

	pluginOptions, e := h.sc.CheckLinkOptionsAgainstConfigs(ctx, link, rootWorkspaces, files, folders)
	if e != nil {
		return nil, e
	} else if pluginOptions.ShareForcePassword && !linkOptions.GetPasswordEnabled() {
		return nil, errors.WithStack(errors.ShareLinkPasswordRequired)
	}

	ownerUser, er := h.IdmUserFromClaims(ctx)
	if er != nil {
		return nil, er
	}

	output, er := h.sc.UpsertLink(ctx, link, linkOptions, ownerUser, parentPolicy, pluginOptions)
	if er != nil {
		return nil, er
	} else {
		return output, nil
	}

}

func (h *SharesHandler) docStoreStatus(ctx context.Context) error {
	return nil
	// TODO - Not Implemented? Returns "the server has been stopped"
	cli := grpc_health_v1.NewHealthClient(grpc.ResolveConn(ctx, common.ServiceDocStoreGRPC))
	_, er := cli.Check(context.Background(), &grpc_health_v1.HealthCheckRequest{})
	return er
}
