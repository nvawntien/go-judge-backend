package handler

import "go-judge-system/services/auth/internal/adapter/inbound/http/handler/admin"

type AdminHandler struct {
	AssignRole *admin.AssignRoleHandler
	Users      *admin.AdminUsersHandler
	Dashboard  *admin.DashboardHandler
}

func NewAdminHandler(assignRole *admin.AssignRoleHandler, users *admin.AdminUsersHandler, dashboard *admin.DashboardHandler) *AdminHandler {
	return &AdminHandler{
		AssignRole: assignRole,
		Users:      users,
		Dashboard:  dashboard,
	}
}
