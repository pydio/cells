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

	"github.com/emicklei/go-restful/v3"
	"go.uber.org/zap"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/pydio/cells/v4/common"
	"github.com/pydio/cells/v4/common/auth"
	"github.com/pydio/cells/v4/common/auth/claim"
	"github.com/pydio/cells/v4/common/client/grpc"
	"github.com/pydio/cells/v4/common/log"
	"github.com/pydio/cells/v4/common/proto/idm"
	"github.com/pydio/cells/v4/common/proto/rest"
	service2 "github.com/pydio/cells/v4/common/proto/service"
	"github.com/pydio/cells/v4/common/service"
	"github.com/pydio/cells/v4/common/service/errors"
	"github.com/pydio/cells/v4/common/service/resources"
	"github.com/pydio/cells/v4/common/utils/permissions"
	"github.com/pydio/cells/v4/idm/share"
)

// SharesHandler implements handler methods for the share REST service.
type SharesHandler struct {
	sc  *share.Client
	ctx context.Context
	resources.ResourceProviderHandler
}

// NewSharesHandler simply creates a new SharesHandler.
func NewSharesHandler(ctx context.Context) *SharesHandler {
	h := new(SharesHandler)
	h.ctx = ctx
	h.sc = share.NewClient(ctx, h)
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

func (h *SharesHandler) IdmUserFromClaims(ctx context.Context) (*idm.User, error) {
	claims := ctx.Value(claim.ContextKey).(claim.Claims)
	if claims.Subject == "" {
		return nil, fmt.Errorf("missing subject on Claims")
	}
	return permissions.SearchUniqueUser(ctx, "", claims.Subject)
}

// PutCell creates or updates a shared room (a.k.a a Cell) via REST API.
func (h *SharesHandler) PutCell(req *restful.Request, rsp *restful.Response) {

	ctx := req.Request.Context()
	var shareRequest rest.PutCellRequest
	err := req.ReadEntity(&shareRequest)
	if err != nil {
		log.Logger(ctx).Error("cannot fetch rest.CellRequest", zap.Error(err))
		service.RestError500(req, rsp, err)
		return
	}
	log.Logger(ctx).Debug("Received Share.Cell API request", zap.Any("input", &shareRequest))
	ownerUser, er := h.IdmUserFromClaims(ctx)
	if er != nil {
		service.RestError403(req, rsp, fmt.Errorf("cannot find user in context"))
		return
	}

	if err := h.docStoreStatus(ctx); err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}

	// Init Root Nodes and check permissions
	hasReadonly, err := h.sc.ParseRootNodes(ctx, shareRequest.Room, shareRequest.CreateEmptyRoot)
	if err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}

	// Detect if one root has an access set via policy
	parentPol, e := h.sc.DetectInheritedPolicy(ctx, shareRequest.Room.RootNodes, nil)
	if e != nil {
		service.RestErrorDetect(req, rsp, e)
		return
	}

	if e := h.sc.CheckCellOptionsAgainstConfigs(ctx, shareRequest.Room); e != nil {
		service.RestErrorDetect(req, rsp, e)
		return
	}

	if output, err := h.sc.UpsertCell(ctx, shareRequest.Room, ownerUser, hasReadonly, parentPol); err != nil {
		service.RestError500(req, rsp, err)
	} else {
		_ = rsp.WriteEntity(output)
	}

}

// GetCell simply retrieves a shared room from its UUID.
func (h *SharesHandler) GetCell(req *restful.Request, rsp *restful.Response) {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")

	workspace, err := h.sc.GetCellWorkspace(ctx, id)
	if err != nil {
		if errors.FromError(err).Code == 404 {
			service.RestError404(req, rsp, err)
		} else {
			service.RestError500(req, rsp, err)
		}
		return
	}
	acl, err := permissions.AccessListFromContextClaims(ctx)
	if err != nil {
		service.RestError403(req, rsp, fmt.Errorf("cannot find access list in context %v", err))
		return
	}

	if output, err := h.sc.WorkspaceToCellObject(ctx, workspace, acl); err != nil {
		service.RestError500(req, rsp, err)
	} else {
		_ = rsp.WriteEntity(output)
	}

}

// DeleteCell loads the workspace and its root nodes and eventually removes room root totally.
func (h *SharesHandler) DeleteCell(req *restful.Request, rsp *restful.Response) {

	ctx := req.Request.Context()
	// Permission checks are done by the client library
	if err := h.sc.DeleteCell(ctx, req.PathParameter("Uuid"), ""); err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}
	_ = rsp.WriteEntity(&rest.DeleteCellResponse{
		Success: true,
	})

}

// PutShareLink creates or updates a link to a shared item.
func (h *SharesHandler) PutShareLink(req *restful.Request, rsp *restful.Response) {

	ctx := req.Request.Context()

	var putRequest rest.PutShareLinkRequest
	if err := req.ReadEntity(&putRequest); err != nil {
		service.RestError500(req, rsp, err)
		return
	}
	if err := h.docStoreStatus(ctx); err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}

	link := putRequest.ShareLink
	rootWorkspaces, files, folders, e := h.sc.CheckLinkRootNodes(ctx, link)
	if e != nil {
		service.RestErrorDetect(req, rsp, e)
		return
	}
	parentPolicy, e := h.sc.DetectInheritedPolicy(ctx, link.RootNodes, rootWorkspaces)
	if e != nil {
		service.RestErrorDetect(req, rsp, e)
		return
	}

	pluginOptions, e := h.sc.CheckLinkOptionsAgainstConfigs(ctx, link, rootWorkspaces, files, folders)
	if e != nil {
		service.RestErrorDetect(req, rsp, e)
		return
	} else if pluginOptions.ShareForcePassword && !putRequest.PasswordEnabled {
		service.RestError403(req, rsp, fmt.Errorf("password is required"))
		return
	}

	ownerUser, er := h.IdmUserFromClaims(ctx)
	if er != nil {
		service.RestError403(req, rsp, fmt.Errorf("cannot find user in context"))
		return
	}

	output, er := h.sc.UpsertLink(ctx, link, &putRequest, ownerUser, parentPolicy, pluginOptions)
	if er != nil {
		service.RestErrorDetect(req, rsp, er)
	} else {
		_ = rsp.WriteEntity(output)
	}
	return

}

// GetShareLink loads link information.
func (h *SharesHandler) GetShareLink(req *restful.Request, rsp *restful.Response) {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")

	output, err := h.ReadableLinkById(ctx, id)
	if err != nil {
		if errors.FromError(err).Code == 404 {
			service.RestError404(req, rsp, err)
		} else {
			service.RestErrorDetect(req, rsp, err)
		}
		return
	}
	_ = rsp.WriteEntity(output)

}

// ReadableLinkById loads a link and enforces READ access on it. It returns a not-found
// error otherwise, to avoid leaking the link's existence to an unauthorized caller.
func (h *SharesHandler) ReadableLinkById(ctx context.Context, id string) (*rest.ShareLink, error) {
	output, err := h.sc.LinkById(ctx, id)
	if err != nil {
		if errors.FromError(err).Code == 404 {
			return nil, errors.NotFound(common.ServiceShare, "cannot find workspace")
		}
		return nil, err
	}
	if !h.MatchPolicies(ctx, id, output.Policies, service2.ResourcePolicyAction_READ) {
		if !h.canReadViaWriteFallback(ctx, id, output.Policies) {
			return nil, errors.NotFound(common.ServiceShare, "cannot find workspace")
		}
	}
	return output, nil
}

// canReadViaWriteFallback implements "WRITE implies READ" (link policies give admins
// WRITE only), unless READ is explicitly denied to the caller specifically. The denial
// check is done directly against the caller's own resolved subjects (user:login,
// profile:X, role:Y, or "*"), not a blind scan for "any" READ-deny entry regardless of
// whose subject it targets -- a deny aimed at one user must not block every other
// caller's fallback. (Routing this through MatchPolicies' forceful-deny detection was
// considered but rejected: ladon's DoPoliciesAllow wraps ErrRequestForcefullyDenied via
// errors.WithStack, so MatchPolicies' "err == ladon.ErrRequestForcefullyDenied" check
// never actually matches -- a separate, pre-existing bug affecting every caller of
// MatchPolicies, out of scope for this fix.)
func (h *SharesHandler) canReadViaWriteFallback(ctx context.Context, id string, policies []*service2.ResourcePolicy) bool {
	if !h.MatchPolicies(ctx, id, policies, service2.ResourcePolicyAction_WRITE) {
		return false
	}
	subjects, err := auth.SubjectsForResourcePolicyQuery(ctx, nil)
	if err != nil {
		return false
	}
	callerSubjects := make(map[string]bool, len(subjects))
	for _, s := range subjects {
		callerSubjects[s] = true
	}
	for _, p := range policies {
		if p.Action == service2.ResourcePolicyAction_READ && p.Effect == service2.ResourcePolicy_deny && callerSubjects[p.Subject] {
			return false
		}
	}
	return true
}

// DeleteShareLink deletes a link information.
func (h *SharesHandler) DeleteShareLink(req *restful.Request, rsp *restful.Response) {

	ctx := req.Request.Context()
	id := req.PathParameter("Uuid")

	if err := h.docStoreStatus(ctx); err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}

	if err := h.sc.DeleteLink(ctx, id); err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}

	log.Auditer(ctx).Info(
		fmt.Sprintf("Removed share link [%s]", id),
		log.GetAuditId(common.AuditLinkUpdate),
		zap.String(common.KeyLinkUuid, id),
		zap.String(common.KeyWorkspaceUuid, id),
	)

	_ = rsp.WriteEntity(&rest.DeleteShareLinkResponse{
		Success: true,
	})

}

// UpdateSharePolicies updates policies associated to the underlying workspace
func (h *SharesHandler) UpdateSharePolicies(req *restful.Request, rsp *restful.Response) {
	var input rest.UpdateSharePoliciesRequest
	if e := req.ReadEntity(&input); e != nil {
		service.RestError500(req, rsp, e)
		return
	}
	ctx := req.Request.Context()
	if err := h.docStoreStatus(ctx); err != nil {
		service.RestErrorDetect(req, rsp, err)
		return
	}
	cli := idm.NewWorkspaceServiceClient(grpc.GetClientConnFromCtx(h.ctx, common.ServiceWorkspace))
	ws, err := permissions.SearchUniqueWorkspace(ctx, input.Uuid, "")
	if err != nil {
		service.RestError500(req, rsp, errors.NotFound("share.not.found", "cannot find associated workspace"))
		return
	}
	if ws.Scope != idm.WorkspaceScope_LINK && ws.Scope != idm.WorkspaceScope_ROOM {
		service.RestError403(req, rsp, errors.NotFound("workspace.not.share", "you are not allowed to use this api to edit workspaces"))
		return
	}
	if !h.MatchPolicies(ctx, ws.UUID, ws.Policies, service2.ResourcePolicyAction_WRITE) {
		service.RestError403(req, rsp, errors.NotFound("share.not.editable", "you are not allowed to edit this share"))
		return
	}

	ws.Policies = input.Policies
	resp, e := cli.CreateWorkspace(ctx, &idm.CreateWorkspaceRequest{Workspace: ws})
	if e != nil {
		service.RestErrorDetect(req, rsp, e)
		return
	}

	log.Logger(ctx).Info("Updated policies for share", zap.String("uuid", input.Uuid))
	log.Auditer(ctx).Info("Updated policies for share", ws.ZapUuid())
	response := &rest.UpdateSharePoliciesResponse{
		Success:                 true,
		Policies:                resp.Workspace.Policies,
		PoliciesContextEditable: resp.Workspace.PoliciesContextEditable,
	}
	_ = rsp.WriteEntity(response)
}

func (h *SharesHandler) docStoreStatus(ctx context.Context) error {
	cli := grpc_health_v1.NewHealthClient(grpc.GetClientConnFromCtx(ctx, common.ServiceDocStore))
	_, er := cli.Check(context.Background(), &grpc_health_v1.HealthCheckRequest{})
	return er
}
