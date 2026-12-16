package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"business-token-api/internal/accounting"
	"business-token-api/internal/commercial"
	"business-token-api/internal/gateway"
	"business-token-api/internal/governance"
	"business-token-api/internal/identity"
	"business-token-api/internal/modelcatalog"
	"business-token-api/internal/observability"
	"business-token-api/internal/usage"
)

const sessionTTL = 24 * time.Hour

func registerAPIRoutes(router *gin.Engine, store *identity.Store, usageStore *usage.Store, accountingStore *accounting.Store, commercialStore *commercial.Store, observabilityStore *observability.Store, governanceStore *governance.Store, catalogStore *modelcatalog.Store, relayService *gateway.Service) {
	if store == nil {
		return
	}

	api := router.Group("/api")
	api.POST("/auth/login", login(store))
	api.POST("/auth/register", register(store))

	authenticated := api.Group("")
	authenticated.Use(authentication(store))
	authenticated.POST("/auth/logout", logout(store))
	authenticated.GET("/auth/session", currentSession)
	authenticated.GET("/organizations", listUserOrganizations(store))
	authenticated.GET("/organizations/:id/seats", listOrganizationSeats(store))
	authenticated.POST("/organizations/:id/seats", allocateOrganizationSeat(store))
	authenticated.DELETE("/organizations/:id/seats/:seat_id", releaseOrganizationSeat(store))
	authenticated.GET("/request-logs", requirePermission("usage:read"), listRequestLogs(store))
	authenticated.GET("/request-logs/:id", requirePermission("usage:read"), getRequestLog(store))
	if usageStore != nil {
		authenticated.GET("/usage/report", requirePermission("usage:read"), usageReport(usageStore))
	}
	if accountingStore != nil {
		authenticated.GET("/finance/overview", requirePermission("finance:read"), financialOverview(accountingStore))
	}
	if observabilityStore != nil {
		authenticated.GET("/system/health", requirePermission("usage:team"), systemHealth(observabilityStore))
	}
	if commercialStore != nil {
		authenticated.GET("/billing/overview", requirePermission("billing:read"), billingOverview(commercialStore))
		authenticated.GET("/console/plan", consolePlan(commercialStore))
		authenticated.GET("/console/team-usage", consoleTeamUsage(commercialStore))
		authenticated.GET("/console/my-usage", consoleMyUsage(commercialStore))
	}
	if governanceStore != nil {
		authenticated.GET("/finance-center", requirePermission("finance:read"), financeCenter(governanceStore))
		authenticated.GET("/finance-center/export.csv", requirePermission("finance:read"), exportFinanceCenter(governanceStore))
		authenticated.GET("/governance/model-prices", requirePermission("billing:read"), modelPrices(governanceStore))
		authenticated.GET("/governance/analysis", requirePermission("analysis:read"), analysis(governanceStore))
		authenticated.GET("/governance/alerts", requirePermission("alert:read"), alertCenter(governanceStore))
		authenticated.POST("/governance/alerts", requirePermission("alert:write"), createAlert(governanceStore, store))
		authenticated.PATCH("/governance/alerts/:id", requirePermission("alert:write"), updateAlert(governanceStore, store))
		authenticated.GET("/governance/settings", requirePermission("settings:read"), orgSettings(governanceStore, store))
		authenticated.PUT("/governance/settings", requirePermission("settings:write"), updateOrgSettings(governanceStore, store))
		authenticated.GET("/governance/members", requirePermission("member:read"), members(governanceStore, store))
	}
	if relayService != nil {
		authenticated.GET("/system/stream-metrics", requirePermission("usage:team"), streamMetrics(relayService))
	}

	keys := authenticated.Group("/api-keys")
	keys.Use(requirePermission("apikey:read"))
	keys.GET("", listAPIKeys(store))
	keys.POST("", requirePermission("apikey:write"), createAPIKey(store))
	keys.POST("/:id/rotate", requirePermission("apikey:write"), rotateAPIKey(store))
	keys.POST("/:id/status", requirePermission("apikey:write"), updateAPIKeyStatus(store))
	keys.DELETE("/:id", requirePermission("apikey:write"), deleteAPIKey(store))
	authenticated.GET("/operation-audits", requirePermission("audit:read"), listOperationAudits(store))
	authenticated.GET("/operation-audits/export.csv", requirePermission("audit:read"), exportOperationAudits(store))
	registerCatalogRoutes(authenticated, catalogStore, store)
	if governanceStore != nil {
		registerOperationsRoutes(authenticated, governanceStore, store)
		admin := router.Group("/admin")
		admin.Use(authentication(store), requirePermission("operations:read"))
		registerOperationsRoutes(admin, governanceStore, store)
	}
}

func registerInternalRoutes(router *gin.Engine, gatewayStore *gateway.DBStore, internalToken string) {
	if gatewayStore == nil {
		return
	}
	guard := func(c *gin.Context) bool {
		if internalToken == "" {
			return c.Request.RemoteAddr == "127.0.0.1" || c.Request.RemoteAddr == "[::1]:0" || strings.HasPrefix(c.Request.RemoteAddr, "127.0.0.1:")
		}
		return c.GetHeader("X-Internal-Token") == internalToken
	}
	router.POST("/internal/entitlement-events", func(c *gin.Context) {
		if !guard(c) {
			c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "internal access forbidden"})
			return
		}
		var event gateway.EntitlementEvent
		if err := c.ShouldBindJSON(&event); err != nil || event.EventID == "" || event.EventType == "" || event.OrgID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "invalid entitlement event"})
			return
		}
		if err := gatewayStore.ApplyEntitlementEvent(c.Request.Context(), event); err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"code": 422, "message": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"event_id": event.EventID, "status": "processed"})
	})
	internal := router.Group("/internal")
	internal.Use(func(c *gin.Context) {
		if !guard(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": 403, "message": "internal access forbidden"})
			return
		}
		c.Next()
	})
	internal.GET("/usage/reports", func(c *gin.Context) {
		from := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
		until := time.Now().Truncate(time.Second)
		if value := c.Query("from"); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "invalid from"})
				return
			}
			from = parsed
		}
		if value := c.Query("to"); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "invalid to"})
				return
			}
			until = parsed
		}
		report, err := gatewayStore.UsageReport(c.Request.Context(), from, until)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "load usage report failed"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": report})
	})
	internal.GET("/reconciliation/runs", func(c *gin.Context) {
		items, err := gatewayStore.ReconciliationRuns(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "load reconciliation runs failed"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	})
	internal.GET("/reconciliation/runs/:id/differences", func(c *gin.Context) {
		runID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "invalid run id"})
			return
		}
		items, err := gatewayStore.ReconciliationDifferences(c.Request.Context(), runID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "load reconciliation differences failed"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	})
}

func registerOperationsRoutes(group *gin.RouterGroup, governanceStore *governance.Store, store *identity.Store) {
	ops := group.Group("/ops")
	ops.Use(requirePermission("operations:read"))
	ops.GET("/dashboard", opsDashboard(governanceStore))
	ops.GET("/recent-requests", opsRecentRequests(governanceStore))
	ops.GET("/models", requirePermission("operations:model:read"), opsModels(governanceStore))
	ops.PATCH("/models/:name/status", requirePermission("operations:model:write"), updateModelStatus(governanceStore, store))
	ops.GET("/organizations", opsOrganizations(governanceStore))
	ops.POST("/organizations", requirePermission("operations:customer:write"), createOrganization(store))
	ops.GET("/organizations/:id/members", opsOrganizationMembers(governanceStore))
	ops.POST("/organizations/:id/members", requirePermission("operations:customer:write"), addOrganizationMember(store))
	ops.PATCH("/organizations/:id/members/:user_id/role", requirePermission("operations:customer:write"), setOrganizationAdmin(store))
	ops.PUT("/organizations/:id/ip-whitelist", requirePermission("operations:customer:write"), setOrgIPWhitelist(governanceStore, store))
	ops.POST("/organizations/:id/admin", requirePermission("operations:customer:write"), setOrgAdmin(governanceStore, store))
	ops.GET("/users", requirePermission("operations:user:read"), opsUsers(governanceStore))
	ops.POST("/users/bulk-status", requirePermission("operations:user:status"), bulkUpdateOpsUserStatus(governanceStore, store))
	ops.GET("/internal-users", requirePermission("operations:user:read"), opsInternalUsers(governanceStore))
	ops.PATCH("/internal-users/:id/role", requirePermission("operations:user:manage"), updateInternalUserRole(governanceStore, store))
	ops.GET("/audits", requirePermission("operations:audit:read"), opsAudits(governanceStore))
	ops.GET("/customers", listCustomers(governanceStore))
	ops.GET("/customers/:id", customerDetail(governanceStore))
	ops.GET("/customer-subscriptions", customerSubscriptions(governanceStore))
	ops.POST("/customer-subscriptions", requirePermission("operations:customer:write"), provisionCustomerSubscription(governanceStore, store))
	ops.GET("/plans", planCatalog(governanceStore))
	ops.GET("/plan-versions", planVersionList(governanceStore))
	ops.POST("/plans", requirePermission("operations:price:submit"), createPlan(governanceStore, store))
	ops.POST("/plans/:id/versions", requirePermission("operations:price:submit"), createPlanVersion(governanceStore, store))
	ops.POST("/plan-versions/:id/approve", requirePermission("operations:price:approve"), approvePlanVersion(governanceStore, store))
	ops.POST("/plan-versions/:id/publish", requirePermission("operations:price:publish"), publishPlanVersion(governanceStore, store))
	ops.POST("/plans/:id/disable", requirePermission("operations:price:publish"), disablePlan(governanceStore, store))
	ops.GET("/ratio-versions", ratioVersions(governanceStore))
	ops.GET("/ratio-schedules", ratioScheduleList(governanceStore))
	ops.GET("/holiday-calendars", holidayCalendarList(governanceStore))
	ops.GET("/holiday-calendars/:id/dates", holidayDateList(governanceStore))
	ops.GET("/channels", channels(governanceStore))
	ops.GET("/routing-rules", routingRules(governanceStore))
	ops.GET("/config-versions", configVersions(governanceStore))
	ops.GET("/reconciliation/runs", reconciliationRuns(governanceStore))
	ops.GET("/reconciliation/runs/:id/differences", reconciliationDifferences(governanceStore))
	ops.GET("/risk-controls", riskControls(governanceStore))
	ops.GET("/metrics", operationsMetrics(governanceStore))

	ops.POST("/ratio-versions", requirePermission("operations:price:submit"), createRatioVersion(governanceStore, store))
	ops.POST("/ratio-schedules", requirePermission("operations:price:submit"), createRatioSchedule(governanceStore, store))
	ops.PATCH("/ratio-schedules/:id", requirePermission("operations:price:submit"), updateRatioSchedule(governanceStore, store))
	ops.POST("/ratio-schedules/:id/status", requirePermission("operations:price:publish"), setRatioScheduleStatus(governanceStore, store))
	ops.POST("/holiday-calendars", requirePermission("operations:price:submit"), createHolidayCalendar(governanceStore, store))
	ops.POST("/holiday-calendars/:id/dates", requirePermission("operations:price:submit"), importHolidayDates(governanceStore, store))
	ops.DELETE("/holiday-calendars/:id/dates/:date", requirePermission("operations:price:submit"), deleteHolidayDate(governanceStore, store))
	ops.POST("/ratio-versions/:id/approve", requirePermission("operations:price:approve"), approveRatioVersion(governanceStore, store))
	ops.POST("/ratio-versions/:id/publish", requirePermission("operations:price:publish"), publishRatioVersion(governanceStore, store))
	ops.POST("/ratio-versions/:id/disable", requirePermission("operations:price:publish"), disableRatioVersion(governanceStore, store))
	ops.POST("/ratio-versions/:id/rollback", requirePermission("operations:price:publish"), rollbackRatioVersion(governanceStore, store))
	ops.POST("/config-versions", requirePermission("operations:release:write"), createConfigVersion(governanceStore, store))
	ops.POST("/config-versions/:id/approve", requirePermission("operations:release:approve"), approveConfigVersion(governanceStore, store))
	ops.POST("/config-versions/:id/release", requirePermission("operations:release:write"), releaseConfigVersion(governanceStore, store))
	ops.POST("/config-versions/:id/rollback", requirePermission("operations:release:write"), rollbackConfigVersion(governanceStore, store))
	ops.POST("/reconciliation/runs", requirePermission("operations:finance:write"), createReconciliationRun(governanceStore, store))
	ops.POST("/reconciliation/differences/:id/approve", requirePermission("operations:finance:approve"), approveDifference(governanceStore, store))
	ops.POST("/reconciliation/differences/:id/resolve", requirePermission("operations:finance:write"), resolveDifference(governanceStore, store))
	ops.POST("/reconciliation/differences/:id/reverse", requirePermission("operations:finance:write"), reverseDifference(governanceStore, store))
	ops.POST("/risk-controls", requirePermission("operations:risk:write"), applyRiskControl(governanceStore, store))
	ops.DELETE("/risk-controls/:id", requirePermission("operations:risk:write"), removeRiskControl(governanceStore, store))
}

func opsDashboard(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		rangeName := c.DefaultQuery("range", "24h")
		until := time.Now().UTC()
		var from time.Time
		bucket := "hour"
		switch rangeName {
		case "24h":
			from = until.Add(-24 * time.Hour)
		case "7d":
			from = until.AddDate(0, 0, -7)
			bucket = "day"
		case "30d":
			from = until.AddDate(0, 0, -30)
			bucket = "day"
		default:
			errorResponse(c, http.StatusBadRequest, "invalid range")
			return
		}
		item, err := store.OpsDashboard(c.Request.Context(), rangeName, from, until, bucket)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load operations dashboard failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func opsModels(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.OpsModels(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load models failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func opsRecentRequests(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
		items, err := store.OpsRecentRequests(c.Request.Context(), limit)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load recent requests failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func updateModelStatus(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Status string `json:"status" binding:"required,oneof=active disabled"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		item, err := store.UpdateModelStatus(c.Request.Context(), c.Param("name"), request.Status)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "model not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "update model status failed")
			return
		}
		auditOperation(auditStore, session, "model", item.ID, "update_status", map[string]any{"status": item.Status})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func opsOrganizations(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.OpsOrganizations(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load organizations failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func opsOrganizationMembers(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		items, err := store.OpsOrganizationMembers(c.Request.Context(), id)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load organization members failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createOrganization(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Code       string `json:"code" binding:"required,min=2,max=64"`
			Name       string `json:"name" binding:"required,max=128"`
			Timezone   string `json:"timezone" binding:"omitempty,max=64"`
			AdminEmail string `json:"admin_email" binding:"required,email,max=255"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization request")
			return
		}
		item, err := store.CreateOrganization(c.Request.Context(), identity.CreateOrganizationOptions{
			Code: request.Code, Name: request.Name, Timezone: request.Timezone, AdminEmail: request.AdminEmail,
		})
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "create organization failed")
			return
		}
		session := current(c)
		auditOperation(store, session, "organization", item.ID, "create", map[string]any{"code": item.Code, "admin_email": request.AdminEmail})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func addOrganizationMember(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		request := struct {
			Email string `json:"email" binding:"required,email,max=255"`
			Role  string `json:"role" binding:"omitempty,oneof=admin member"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization member request")
			return
		}
		item, err := store.AddOrganizationMember(c.Request.Context(), orgID, identity.AddOrganizationMemberOptions{
			Email: request.Email, Role: request.Role,
		})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "user not found")
				return
			}
			errorResponse(c, http.StatusBadRequest, "add organization member failed")
			return
		}
		session := current(c)
		auditOperation(store, session, "organization", orgID, "add_member", map[string]any{"user_id": item.UserID, "role": item.Role})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func setOrganizationAdmin(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization member id")
			return
		}
		request := struct {
			Role string `json:"role" binding:"required,oneof=admin member"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization role")
			return
		}
		if request.Role != "admin" {
			errorResponse(c, http.StatusBadRequest, "only setting an administrator is supported")
			return
		}
		item, err := store.SetOrganizationAdmin(c.Request.Context(), orgID, userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "organization member not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "update organization admin failed")
			return
		}
		session := current(c)
		auditOperation(store, session, "organization", orgID, "set_admin", map[string]any{"user_id": userID})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func listUserOrganizations(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListOrganizationsForUser(c.Request.Context(), current(c).User.ID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load organizations failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

// register creates an external account via phone + verification code and
// immediately issues a session. The code is format-checked only because no
// SMS provider is integrated yet. Registering with the phone of a pending
// seat-invitation account activates that account and inherits its seats.
func register(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Phone       string `json:"phone" binding:"required"`
			Code        string `json:"code" binding:"required"`
			Email       string `json:"email" binding:"omitempty,email,max=255"`
			DisplayName string `json:"display_name" binding:"omitempty,max=64"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid registration request")
			return
		}
		user, err := store.Register(c.Request.Context(), identity.RegisterOptions{
			Phone: request.Phone, Code: request.Code,
			Email: request.Email, DisplayName: request.DisplayName,
		})
		if err != nil {
			switch {
			case errors.Is(err, identity.ErrPhoneExists):
				errorResponse(c, http.StatusConflict, "phone already registered")
			case errors.Is(err, identity.ErrEmailExists):
				errorResponse(c, http.StatusConflict, "email already registered")
			case errors.Is(err, identity.ErrInvalidPhone):
				errorResponse(c, http.StatusBadRequest, "valid phone number is required")
			case errors.Is(err, identity.ErrInvalidCode):
				errorResponse(c, http.StatusBadRequest, "verification code must be 6 digits")
			default:
				errorResponse(c, http.StatusBadRequest, "register failed")
			}
			return
		}
		token, session, err := store.LoginByPhone(c.Request.Context(), request.Phone, request.Code, sessionTTL)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "register succeeded but session creation failed")
			return
		}
		auditOperation(store, session, "user", user.ID, "register", map[string]any{})
		c.JSON(http.StatusCreated, sessionResponse(token, session))
	}
}

func organizationRoleGuard(store *identity.Store, c *gin.Context, orgID int64, adminOnly bool) bool {
	role, err := store.OrganizationRole(c.Request.Context(), orgID, current(c).User.ID)
	if err != nil || role == "" {
		errorResponse(c, http.StatusForbidden, "organization access denied")
		return false
	}
	if adminOnly && role != "admin" {
		errorResponse(c, http.StatusForbidden, "organization administrator required")
		return false
	}
	return true
}

func seatErrorResponse(c *gin.Context, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		errorResponse(c, http.StatusForbidden, "organization access denied")
	case errors.Is(err, identity.ErrPhoneUnavailable):
		errorResponse(c, http.StatusConflict, "phone number account is unavailable")
	case errors.Is(err, identity.ErrSeatAlreadyAllocated):
		errorResponse(c, http.StatusConflict, "user already holds an active seat of this type")
	case errors.Is(err, identity.ErrSeatCapacity):
		errorResponse(c, http.StatusConflict, "seat capacity exhausted")
	case errors.Is(err, identity.ErrNoActivePlan),
		errors.Is(err, identity.ErrSubscriptionMissingPlan),
		errors.Is(err, identity.ErrInvalidSeatType),
		errors.Is(err, identity.ErrInvalidPhone):
		errorResponse(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, sql.ErrNoRows):
		errorResponse(c, http.StatusNotFound, "seat not found")
	default:
		errorResponse(c, http.StatusInternalServerError, "seat operation failed")
	}
}

func listOrganizationSeats(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || orgID <= 0 {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		if !organizationRoleGuard(store, c, orgID, false) {
			return
		}
		seatType := c.DefaultQuery("seat_type", identity.SeatTypeCodingPlan)
		overview, err := store.ListOrganizationSeats(c.Request.Context(), orgID, seatType)
		if err != nil {
			seatErrorResponse(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": overview})
	}
}

// allocateOrganizationSeat adds an organization member identified by phone
// number and binds a plan seat in one step. Name and email are org-scoped:
// the same person may carry different values in different organizations.
func allocateOrganizationSeat(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || orgID <= 0 {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		request := struct {
			Phone       string `json:"phone" binding:"required"`
			DisplayName string `json:"display_name" binding:"omitempty,max=64"`
			Email       string `json:"email" binding:"omitempty,email,max=255"`
			SeatType    string `json:"seat_type" binding:"omitempty,oneof=coding_plan token_plan"`
			ProjectID   string `json:"project_id" binding:"omitempty,max=128"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid seat allocation request")
			return
		}
		if request.SeatType == "" {
			request.SeatType = identity.SeatTypeCodingPlan
		}
		if !organizationRoleGuard(store, c, orgID, true) {
			return
		}
		session := current(c)
		seat, err := store.AllocateSeat(c.Request.Context(), orgID, identity.AllocateSeatOptions{
			ActorID: session.User.ID, Phone: request.Phone,
			DisplayName: request.DisplayName, Email: request.Email,
			SeatType: request.SeatType, ProjectID: request.ProjectID,
		})
		if err != nil {
			seatErrorResponse(c, err)
			return
		}
		auditOperation(store, session, "seat", seat.ID, "allocate", map[string]any{
			"org_id": orgID, "user_id": seat.UserID, "seat_type": seat.SeatType, "phone": seat.Phone != "",
		})
		c.JSON(http.StatusCreated, gin.H{"item": seat})
	}
}

func releaseOrganizationSeat(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || orgID <= 0 {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		seatID, err := strconv.ParseInt(c.Param("seat_id"), 10, 64)
		if err != nil || seatID <= 0 {
			errorResponse(c, http.StatusBadRequest, "invalid seat id")
			return
		}
		if !organizationRoleGuard(store, c, orgID, true) {
			return
		}
		session := current(c)
		seat, err := store.ReleaseSeat(c.Request.Context(), orgID, session.User.ID, seatID)
		if err != nil {
			seatErrorResponse(c, err)
			return
		}
		auditOperation(store, session, "seat", seat.ID, "release", map[string]any{
			"org_id": orgID, "user_id": seat.UserID, "seat_type": seat.SeatType,
		})
		c.JSON(http.StatusOK, gin.H{"item": seat})
	}
}

func opsUsers(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.OpsUsers(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load external users failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func opsInternalUsers(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.OpsInternalUsers(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load internal users failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func updateInternalUserRole(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid user id")
			return
		}
		request := struct {
			Role string `json:"role" binding:"required"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		if id == session.User.ID && request.Role != session.Role {
			errorResponse(c, http.StatusConflict, "cannot change your own role")
			return
		}
		if err := store.UpdateInternalUserRole(c.Request.Context(), id, request.Role); err != nil {
			errorResponse(c, http.StatusBadRequest, "update user role failed")
			return
		}
		auditOperation(auditStore, session, "internal_user", id, "update_role", map[string]any{"role": request.Role})
		c.Status(http.StatusNoContent)
	}
}

func bulkUpdateOpsUserStatus(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			UserIDs []int64 `json:"user_ids" binding:"required,min=1"`
			Status  string  `json:"status" binding:"required,oneof=active suspended"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		filtered := make([]int64, 0, len(request.UserIDs))
		roleByUser := map[int64]string{}
		if session.Role != identity.RoleOpsSuperAdmin {
			users, err := store.OpsUsers(c.Request.Context())
			if err != nil {
				errorResponse(c, http.StatusInternalServerError, "load users failed")
				return
			}
			for _, user := range users {
				roleByUser[user.ID] = user.Role
			}
		}
		for _, id := range request.UserIDs {
			if id != session.User.ID {
				if session.Role != identity.RoleOpsSuperAdmin && strings.HasPrefix(roleByUser[id], "ops_") {
					errorResponse(c, http.StatusForbidden, "only super admin can change operations accounts")
					return
				}
				filtered = append(filtered, id)
			}
		}
		changed, err := store.BulkUpdateOpsUserStatus(c.Request.Context(), filtered, request.Status)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "update users failed")
			return
		}
		for _, id := range filtered {
			auditOperation(auditStore, session, "user", id, "bulk_"+request.Status, nil)
		}
		c.JSON(http.StatusOK, gin.H{"changed": changed})
	}
}

func opsAudits(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "150"))
		items, err := store.OpsAudits(c.Request.Context(), limit)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load audits failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func auditOperation(store *identity.Store, session *identity.Session, resource string, id int64, action string, detail map[string]any) {
	_ = store.CreateOperationAudit(context.Background(), identity.OperationAudit{
		ActorType: session.UserType, ActorUserID: session.User.ID, TargetType: session.UserType,
		TargetUserID: session.User.ID, ResourceType: resource, ResourceID: id, Action: action, Detail: detail,
	})
}

func login(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Email    string `json:"email" binding:"omitempty,email"`
			Password string `json:"password" binding:"omitempty"`
			Phone    string `json:"phone" binding:"omitempty"`
			Code     string `json:"code" binding:"omitempty"`
			Surface  string `json:"surface" binding:"omitempty,oneof=ops customer"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		if request.Phone != "" {
			if request.Surface == "ops" {
				errorResponse(c, http.StatusBadRequest, "phone login is only available for customer accounts")
				return
			}
			token, session, err := store.LoginByPhone(c.Request.Context(), request.Phone, request.Code, sessionTTL)
			if err != nil {
				errorResponse(c, http.StatusUnauthorized, "invalid phone or verification code")
				return
			}
			c.JSON(http.StatusOK, sessionResponse(token, session))
			return
		}
		if request.Email == "" || request.Password == "" {
			errorResponse(c, http.StatusBadRequest, "email/password or phone/code is required")
			return
		}
		accountType := "external"
		if request.Surface == "ops" {
			accountType = "internal"
		}
		token, session, err := store.Login(c.Request.Context(), request.Email, request.Password, sessionTTL, accountType)
		if err != nil {
			errorResponse(c, http.StatusUnauthorized, "invalid email or password")
			return
		}
		c.JSON(http.StatusOK, sessionResponse(token, session))
	}
}

func authentication(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, err := store.GetSession(c.Request.Context(), bearerToken(c))
		if err != nil {
			errorResponse(c, http.StatusUnauthorized, "authentication required")
			c.Abort()
			return
		}
		c.Set("session", session)
		c.Set("role", session.Role)
		c.Next()
	}
}

func requirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		roleText, _ := role.(string)
		if !identity.HasPermission(roleText, permission) {
			errorResponse(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		c.Next()
	}
}

func logout(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := store.Logout(c.Request.Context(), bearerToken(c)); err != nil {
			errorResponse(c, http.StatusInternalServerError, "logout failed")
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func currentSession(c *gin.Context) {
	session, _ := c.Get("session")
	c.JSON(http.StatusOK, sessionResponse("", session.(*identity.Session)))
}

func parseTimeRange(c *gin.Context) (time.Time, time.Time, bool) {
	until := time.Time{}
	from := time.Time{}
	if value := c.Query("until"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid until")
			return from, until, false
		}
		until = parsed
	}
	if value := c.Query("from"); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid from")
			return from, until, false
		}
		from = parsed
	}
	if !from.IsZero() && !until.IsZero() && !from.Before(until) {
		errorResponse(c, http.StatusBadRequest, "invalid time range")
		return from, until, false
	}
	return from, until, true
}

func writeCSV(c *gin.Context, body string) {
	c.Header("Content-Disposition", `attachment; filename="export.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(body))
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func usageReport(store *usage.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := current(c)
		scope := c.DefaultQuery("scope", "my")
		if scope == "team" && !identity.HasPermission(session.Role, "usage:team") {
			scope = "my"
		}
		report, err := store.Report(c.Request.Context(), session.User.ID, scope, c.DefaultQuery("range", "day"))
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load usage report failed")
			return
		}
		c.JSON(http.StatusOK, report)
	}
}

func financialOverview(store *accounting.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := current(c)
		overview, err := store.FinancialOverview(c.Request.Context(), session.User.ID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load finance overview failed")
			return
		}
		c.JSON(http.StatusOK, overview)
	}
}

func streamMetrics(service *gateway.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, service.StreamMetrics())
	}
}

func systemHealth(store *observability.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		report, err := store.Report(c.Request.Context(), c.DefaultQuery("range", "7d"))
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load system health failed")
			return
		}
		c.JSON(http.StatusOK, report)
	}
}

func listAPIKeys(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := current(c)
		keys, err := store.ListAPIKeys(c.Request.Context(), session.User.ID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load API keys failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": keys})
	}
}

func createAPIKey(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Name               string   `json:"name" binding:"required,max=64"`
			OrganizationID     int64    `json:"organization_id" binding:"omitempty,min=1"`
			KeyType            string   `json:"key_type" binding:"omitempty,oneof=standard coding_plan token_plan"`
			AllowedModels      []string `json:"allowed_models" binding:"omitempty,dive,max=64"`
			RateLimitPerMinute int      `json:"rate_limit_per_minute" binding:"omitempty,min=1,max=10000"`
			ExpiresInDays      int      `json:"expires_in_days" binding:"omitempty,min=1,max=3650"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		var organizationID *int64
		if request.OrganizationID > 0 {
			organizationID = &request.OrganizationID
		}
		key, plaintext, err := store.CreateAPIKey(c.Request.Context(), session.User.ID, identity.CreateAPIKeyOptions{
			Name: strings.TrimSpace(request.Name), OrgID: organizationID, KeyType: request.KeyType, AllowedModels: request.AllowedModels,
			RateLimitPerMinute: request.RateLimitPerMinute, ExpiresInDays: request.ExpiresInDays,
		})
		if err != nil {
			if errors.Is(err, identity.ErrForbidden) {
				errorResponse(c, http.StatusForbidden, "user is not a member of the organization")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "create API key failed")
			return
		}
		_ = store.CreateOperationAudit(c.Request.Context(), identity.OperationAudit{
			ActorUserID: session.User.ID, TargetUserID: session.User.ID, ResourceType: "api_key", ResourceID: key.ID,
			Action: "create", Detail: map[string]any{"name": key.Name, "key_type": key.KeyType},
		})
		c.JSON(http.StatusCreated, gin.H{"item": key, "secret": plaintext})
	}
}

func rotateAPIKey(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := current(c)
		keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid api key id")
			return
		}
		key, secret, err := store.RotateAPIKey(c.Request.Context(), session.User.ID, keyID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "api key not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "rotate API key failed")
			return
		}
		_ = store.CreateOperationAudit(c.Request.Context(), identity.OperationAudit{
			ActorUserID: session.User.ID, TargetUserID: session.User.ID, ResourceType: "api_key", ResourceID: key.ID,
			Action: "rotate", Detail: map[string]any{"key_prefix": key.KeyPrefix},
		})
		c.JSON(http.StatusOK, gin.H{"item": key, "secret": secret})
	}
}

func updateAPIKeyStatus(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := current(c)
		keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid api key id")
			return
		}
		request := struct {
			Status string `json:"status" binding:"required,oneof=active disabled"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		key, err := store.UpdateAPIKeyStatus(c.Request.Context(), session.User.ID, keyID, request.Status)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "api key not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "update API key failed")
			return
		}
		_ = store.CreateOperationAudit(c.Request.Context(), identity.OperationAudit{
			ActorUserID: session.User.ID, TargetUserID: session.User.ID, ResourceType: "api_key", ResourceID: key.ID,
			Action: "status", Detail: map[string]any{"status": key.Status},
		})
		c.JSON(http.StatusOK, gin.H{"item": key})
	}
}

func deleteAPIKey(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		session := current(c)
		keyID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid api key id")
			return
		}
		key, err := store.UpdateAPIKeyStatus(c.Request.Context(), session.User.ID, keyID, "deleted")
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "api key not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "delete API key failed")
			return
		}
		_ = store.CreateOperationAudit(c.Request.Context(), identity.OperationAudit{
			ActorUserID: session.User.ID, TargetUserID: session.User.ID, ResourceType: "api_key", ResourceID: key.ID,
			Action: "delete", Detail: map[string]any{"name": key.Name},
		})
		c.Status(http.StatusNoContent)
	}
}

func listOperationAudits(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := 50
		if value := c.Query("limit"); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed <= 0 || parsed > 200 {
				errorResponse(c, http.StatusBadRequest, "invalid limit")
				return
			}
			limit = parsed
		}
		audits, err := store.ListOperationAudits(c.Request.Context(), current(c).User.ID, limit)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load operation audits failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": audits})
	}
}

func exportOperationAudits(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		audits, err := store.ListOperationAudits(c.Request.Context(), current(c).User.ID, 200)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "export operation audits failed")
			return
		}
		var builder strings.Builder
		builder.WriteString("id,created_at,actor,resource,resource_id,action,detail\n")
		for _, audit := range audits {
			fmt.Fprintf(&builder, "%d,%s,%d,%s,%d,%s,\"%s\"\n", audit.ID, audit.CreatedAt.Format(time.RFC3339), audit.ActorUserID, audit.ResourceType, audit.ResourceID, audit.Action, strings.ReplaceAll(string(mustJSON(audit.Detail)), `"`, `""`))
		}
		writeCSV(c, builder.String())
	}
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		return []byte("{}")
	}
	return data
}

func consoleTeamUsage(store *commercial.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		rangeName := c.DefaultQuery("range", "7d")
		session := current(c)
		item, err := store.TeamUsage(c.Request.Context(), session.User.ID, "coding_plan", rangeName)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load team usage failed")
			return
		}
		if !item.IsOrgAdmin {
			errorResponse(c, http.StatusForbidden, "team usage is only visible to organization admins")
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func consolePlan(store *commercial.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		planType := c.DefaultQuery("plan_type", "coding_plan")
		session := current(c)
		item, err := store.ConsolePlanOverview(c.Request.Context(), session.User.ID, planType)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, err.Error())
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func consoleMyUsage(store *commercial.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		rangeName := c.DefaultQuery("range", "7d")
		session := current(c)
		item, err := store.MyUsage(c.Request.Context(), session.User.ID, rangeName)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load my usage failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func billingOverview(store *commercial.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		overview, err := store.Overview(c.Request.Context(), current(c).User.ID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load billing overview failed")
			return
		}
		c.JSON(http.StatusOK, overview)
	}
}

func registerRelayRoutes(router *gin.Engine, service *gateway.Service) {
	if service == nil {
		return
	}
	router.GET("/v1/models", func(c *gin.Context) {
		items, policy := service.AllowedModels(c.Request.Context(), bearerToken(c), c.ClientIP())
		if policy != nil {
			c.Header("X-Gateway-Request-Id", c.GetString("request_id"))
			c.JSON(policy.Status, gin.H{"error": gin.H{"message": policy.Message, "type": "gateway_error", "code": policy.Code}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"object": "list", "data": items})
	})
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		request := gateway.ChatRequest{}
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gateway.OpenAIError{Message: "invalid request", Type: "gateway_error", Code: "INVALID_REQUEST"}})
			return
		}
		requestID, _ := c.Get("request_id")
		traceID, _ := c.Get("trace_id")
		requestIDText, _ := requestID.(string)
		traceIDText, _ := traceID.(string)
		idempotencyKey := c.GetHeader("Idempotency-Key")
		setResultHeaders := func(result gateway.Result) {
			for name, value := range result.Headers {
				c.Header(name, value)
			}
		}
		if request.Stream {
			result := service.RelayStream(c.Request.Context(), bearerToken(c), c.ClientIP(), request, requestIDText, traceIDText, idempotencyKey, &sseWriter{writer: c.Writer})
			setResultHeaders(result)
			if len(result.Body) > 0 {
				c.Data(result.HTTPStatus, "application/json", result.Body)
			} else if result.Error != nil {
				c.JSON(result.HTTPStatus, gin.H{"error": gateway.OpenAIError{Message: result.Error.Message, Type: "gateway_error", Code: result.Error.Code}})
			}
			return
		}
		result := service.RelayChat(c.Request.Context(), bearerToken(c), c.ClientIP(), request, requestIDText, traceIDText, idempotencyKey)
		setResultHeaders(result)
		if len(result.Body) > 0 {
			c.Data(result.HTTPStatus, "application/json", result.Body)
		} else if result.Error != nil {
			c.JSON(result.HTTPStatus, gin.H{"error": gateway.OpenAIError{Message: result.Error.Message, Type: "gateway_error", Code: result.Error.Code}})
		}

	})

	router.POST("/v1/messages", func(c *gin.Context) {
		request := gateway.AnthropicRequest{}
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"type": "error", "error": gin.H{"type": "invalid_request_error", "message": "invalid request"}})
			return
		}
		requestIDText, _ := c.Get("request_id")
		traceIDText, _ := c.Get("trace_id")
		traceID, _ := requestIDText.(string)
		traceIDValue, _ := traceIDText.(string)
		idempotencyKey := c.GetHeader("Idempotency-Key")
		setResultHeaders := func(result gateway.Result) {
			for name, value := range result.Headers {
				c.Header(name, value)
			}
		}
		if request.Stream {
			result := service.RelayAnthropicStream(c.Request.Context(), bearerToken(c), c.ClientIP(), request, traceID, traceIDValue, idempotencyKey, &sseWriter{writer: c.Writer})
			setResultHeaders(result)
			if len(result.Body) > 0 {
				contentType := c.Writer.Header().Get("Content-Type")
				if contentType == "" {
					contentType = "text/event-stream"
				}
				c.Data(result.HTTPStatus, contentType, result.Body)
				return
			}
			c.JSON(result.HTTPStatus, gin.H{"type": "error", "error": gin.H{"type": "gateway_error", "message": result.Error.Message}})
			return
		}
		result := service.RelayAnthropic(c.Request.Context(), bearerToken(c), c.ClientIP(), request, traceID, traceIDValue, idempotencyKey)
		setResultHeaders(result)
		if len(result.Body) > 0 {
			c.Data(result.HTTPStatus, "application/json", result.Body)
			return
		}
		message := "gateway error"
		if result.Error != nil {
			message = result.Error.Message
		}
		c.JSON(result.HTTPStatus, gin.H{"type": "error", "error": gin.H{"type": "gateway_error", "message": message}})
	})
}

func financeCenter(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		from, until, ok := parseTimeRange(c)
		if !ok {
			return
		}
		center, err := store.FinanceCenter(c.Request.Context(), current(c).User.ID, from, until)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load finance center failed")
			return
		}
		c.JSON(http.StatusOK, center)
	}
}

func exportFinanceCenter(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		from, until, ok := parseTimeRange(c)
		if !ok {
			return
		}
		center, err := store.FinanceCenter(c.Request.Context(), current(c).User.ID, from, until)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "export finance center failed")
			return
		}
		var builder strings.Builder
		builder.WriteString("type,period_or_order,amount,status,detail\n")
		for _, bill := range center.Bills {
			fmt.Fprintf(&builder, "bill,%s,%d,settled,%d requests\n", bill.PeriodStart, bill.CostCNYMicro, bill.Requests)
		}
		for _, order := range center.Orders {
			fmt.Fprintf(&builder, "order,%s,%d,%s,%s\n", order.OrderNo, order.Amount, order.Status, deref(order.ExternalID))
		}
		for _, recharge := range center.Recharges {
			fmt.Fprintf(&builder, "recharge,%s,%d,%s,%s\n", recharge.OrderNo, recharge.Amount, recharge.Status, recharge.SyncStatus)
		}
		writeCSV(c, builder.String())
	}
}

func modelPrices(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ModelPrices(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load model prices failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func analysis(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		from, until, ok := parseTimeRange(c)
		if !ok {
			return
		}
		report, err := store.Analysis(c.Request.Context(), current(c).User.ID, governance.AnalysisFilter{
			Dimension: c.DefaultQuery("dimension", "model"), From: from, Until: until,
		})
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "load analysis failed")
			return
		}
		c.JSON(http.StatusOK, report)
	}
}

func alertCenter(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := current(c).User.ID
		rules, err := store.ListAlertRules(c.Request.Context(), userID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load alert rules failed")
			return
		}
		events, err := store.ListAlertEvents(c.Request.Context(), userID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load alert events failed")
			return
		}
		notifications, err := store.ListNotifications(c.Request.Context(), userID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load notifications failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"rules": rules, "events": events, "notifications": notifications})
	}
}

func createAlert(store *governance.Store, identityStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestBody := struct {
			Name            string  `json:"name" binding:"required"`
			Metric          string  `json:"metric" binding:"required"`
			Operator        string  `json:"operator" binding:"required"`
			Threshold       float64 `json:"threshold" binding:"gte=0"`
			DurationMinutes int     `json:"duration_minutes" binding:"gte=1"`
			Enabled         bool    `json:"enabled"`
		}{}
		if err := c.ShouldBindJSON(&requestBody); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid alert rule")
			return
		}
		rule, err := store.CreateAlertRule(c.Request.Context(), current(c).User.ID, governance.AlertRule{
			Name: requestBody.Name, Metric: requestBody.Metric, Operator: requestBody.Operator,
			Threshold: requestBody.Threshold, DurationMinutes: requestBody.DurationMinutes, Enabled: requestBody.Enabled,
		})
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "create alert rule failed")
			return
		}
		_ = identityStore.CreateOperationAudit(c.Request.Context(), identity.OperationAudit{
			ActorUserID: current(c).User.ID, TargetUserID: current(c).User.ID, ResourceType: "alert_rule", ResourceID: rule.ID,
			Action: "create", Detail: map[string]any{"after": map[string]any{"name": rule.Name, "metric": rule.Metric, "threshold": rule.Threshold, "enabled": rule.Enabled}},
		})
		c.JSON(http.StatusCreated, gin.H{"item": rule})
	}
}

func updateAlert(store *governance.Store, identityStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		ruleID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid alert rule id")
			return
		}
		requestBody := struct {
			Enabled bool `json:"enabled"`
		}{}
		if err := c.ShouldBindJSON(&requestBody); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid alert rule")
			return
		}
		if err := store.UpdateAlertRule(c.Request.Context(), current(c).User.ID, ruleID, requestBody.Enabled); err != nil {
			errorResponse(c, http.StatusNotFound, "alert rule not found")
			return
		}
		_ = identityStore.CreateOperationAudit(c.Request.Context(), identity.OperationAudit{
			ActorUserID: current(c).User.ID, TargetUserID: current(c).User.ID, ResourceType: "alert_rule", ResourceID: ruleID,
			Action: "update", Detail: map[string]any{"after": map[string]any{"enabled": requestBody.Enabled}},
		})
		c.JSON(http.StatusOK, gin.H{"id": ruleID, "enabled": requestBody.Enabled})
	}
}

func errorResponse(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"code": status, "message": message})
}

func current(c *gin.Context) *identity.Session {
	value, _ := c.Get("session")
	session, _ := value.(*identity.Session)
	return session
}

func sessionResponse(token string, session *identity.Session) gin.H {
	response := gin.H{"user": session.User, "user_type": session.UserType, "role": session.Role, "menus": identity.Menus(session.Role)}
	if token != "" {
		response["token"] = token
	}
	return response
}

func bearerToken(c *gin.Context) string {
	authorization := c.GetHeader("Authorization")
	if strings.HasPrefix(authorization, "Bearer ") {
		return strings.TrimSpace(authorization[len("Bearer "):])
	}
	authorization = c.GetHeader("X-API-Key")
	if authorization != "" {
		return strings.TrimSpace(authorization)
	}
	return ""
}

type sseWriter struct{ writer gin.ResponseWriter }

func (w *sseWriter) Write(data []byte) (int, error) { return w.writer.Write(data) }
func (w *sseWriter) Flush()                         { w.writer.Flush() }

func listRequestLogs(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		from, until, ok := parseTimeRange(c)
		if !ok {
			return
		}
		apiKeyID := int64(0)
		if value := c.Query("api_key_id"); value != "" {
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil || parsed <= 0 {
				errorResponse(c, http.StatusBadRequest, "invalid api key id")
				return
			}
			apiKeyID = parsed
		}
		limit := 50
		if value := c.Query("limit"); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed <= 0 || parsed > 200 {
				errorResponse(c, http.StatusBadRequest, "invalid limit")
				return
			}
			limit = parsed
		}
		items, err := store.ListRequestLogs(c.Request.Context(), identity.RequestLogFilter{
			UserID: current(c).User.ID, APIKeyID: apiKeyID, Model: c.Query("model"),
			Status: c.Query("status"), Since: from, Until: until, Limit: limit,
		})
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load request logs failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func getRequestLog(store *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request log id")
			return
		}
		item, err := store.GetRequestLog(c.Request.Context(), current(c).User.ID, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "request log not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "load request log failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func customerSubscriptions(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		planType := c.DefaultQuery("plan_type", "coding_plan")
		if planType != "coding_plan" && planType != "token_plan" {
			errorResponse(c, http.StatusBadRequest, "plan_type must be coding_plan or token_plan")
			return
		}
		list, err := store.ListOrgSubscriptions(c.Request.Context(), planType)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load customer subscriptions failed")
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func provisionCustomerSubscription(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			OrgID         int64      `json:"org_id" binding:"required,min=1"`
			PlanVersionID int64      `json:"plan_version_id" binding:"required,min=1"`
			SeatCount     int        `json:"seat_count" binding:"required,min=1"`
			ExpiresAt     *time.Time `json:"expires_at"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid subscription request")
			return
		}
		item, err := store.ProvisionOrgSubscription(c.Request.Context(), governance.ProvisionOrgSubscriptionInput{
			OrgID:         request.OrgID,
			PlanVersionID: request.PlanVersionID,
			SeatCount:     request.SeatCount,
			ExpiresAt:     request.ExpiresAt,
		})
		if err != nil {
			errorResponse(c, http.StatusConflict, err.Error())
			return
		}
		session := current(c)
		auditOperation(auditStore, session, "subscription", item.ID, "provision", map[string]any{
			"org_id": item.OrgID, "org_name": item.OrgName, "plan_version_id": item.PlanVersionID,
			"tier": item.Tier, "seat_count": item.SeatCount, "expires_at": item.ExpiresAt,
		})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func listCustomers(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListCustomers(c.Request.Context(), c.Query("risk"))
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load customers failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func customerDetail(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid customer id")
			return
		}
		item, err := store.CustomerDetail(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "customer not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "load customer failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func organizationContext(c *gin.Context, store *identity.Store) (int64, string, bool) {
	requestedID := int64(0)
	if raw := c.Query("organization_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return 0, "", false
		}
		requestedID = parsed
	}
	var requested *int64
	if requestedID > 0 {
		requested = &requestedID
	}
	orgID, role, err := store.ResolveOrganizationID(c.Request.Context(), current(c).User.ID, requested)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			errorResponse(c, http.StatusNotFound, "user has no organization context")
			return 0, "", false
		}
		errorResponse(c, http.StatusInternalServerError, "load organization context failed")
		return 0, "", false
	}
	return orgID, role, true
}

func orgSettings(store *governance.Store, identityStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, _, ok := organizationContext(c, identityStore)
		if !ok {
			return
		}
		settings, err := store.OrgSettings(c.Request.Context(), orgID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load organization settings failed")
			return
		}
		c.JSON(http.StatusOK, settings)
	}
}

func updateOrgSettings(store *governance.Store, identityStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, role, ok := organizationContext(c, identityStore)
		if !ok {
			return
		}
		if role != "admin" {
			errorResponse(c, http.StatusForbidden, "organization administrator required")
			return
		}
		requestBody := struct {
			MFARequired    bool     `json:"mfa_required"`
			IPWhitelist    []string `json:"ip_whitelist" binding:"max=100"`
			SessionMinutes int      `json:"session_minutes" binding:"gte=5,lte=10080"`
		}{}
		if err := c.ShouldBindJSON(&requestBody); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization settings")
			return
		}
		before, _ := store.OrgSettings(c.Request.Context(), orgID)
		settings, err := store.UpdateOrgSettings(c.Request.Context(), orgID, governance.OrgSettings{
			MFARequired: requestBody.MFARequired, IPWhitelist: requestBody.IPWhitelist, SessionMinutes: requestBody.SessionMinutes,
		})
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "update organization settings failed")
			return
		}
		session := current(c)
		auditOperation(identityStore, session, "organization", orgID, "update_settings", map[string]any{"before": before, "after": settings})
		c.JSON(http.StatusOK, settings)
	}
}

func members(store *governance.Store, identityStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, _, ok := organizationContext(c, identityStore)
		if !ok {
			return
		}
		items, err := store.ListMembers(c.Request.Context(), orgID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load members failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "organization_id": orgID})
	}
}

func planCatalog(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListPlans(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load plans failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func planVersionList(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		planID, err := strconv.ParseInt(c.DefaultQuery("plan_id", "0"), 10, 64)
		if err != nil || planID < 0 {
			errorResponse(c, http.StatusBadRequest, "invalid plan id")
			return
		}
		items, err := store.ListPlanVersions(c.Request.Context(), planID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load plan versions failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func parsePlanVersionRequest(c *gin.Context) (governance.PlanVersionInput, bool) {
	request := struct {
		PlanID         int64    `json:"plan_id" binding:"required,min=1"`
		BillingMode    string   `json:"billing_mode" binding:"required,oneof=balance period seat hybrid api coding_plan token_plan"`
		Tier           string   `json:"tier" binding:"omitempty,oneof=basic standard advanced flagship"`
		PriceCNYMicro  int64    `json:"price_cny_micro" binding:"min=0"`
		PeriodType     string   `json:"period_type" binding:"omitempty,oneof=monthly quarterly yearly custom"`
		ValidityDays   *int64   `json:"validity_days" binding:"omitempty,min=1,max=36500"`
		BaseCredits    int64    `json:"base_credits" binding:"min=0"`
		BalanceCredits int64    `json:"balance_credits" binding:"min=0"`
		OverflowPolicy string   `json:"overflow_policy" binding:"omitempty,oneof=reject downgrade organizational_pool booster"`
		RateLimitTPS   int64    `json:"rate_limit_tps" binding:"min=0"`
		RateLimitRPM   int64    `json:"rate_limit_rpm" binding:"min=0"`
		RateLimitTPM   int64    `json:"rate_limit_tpm" binding:"min=0"`
		Concurrency    int64    `json:"concurrency_limit" binding:"min=0"`
		Models         []string `json:"models" binding:"omitempty,dive,max=64"`
		SeatTemplates  []struct {
			SeatType           string `json:"seat_type" binding:"required,oneof=api coding_plan token_plan"`
			SceneRatioSelector string `json:"scene_ratio_selector" binding:"omitempty,max=64"`
			FiveHourCredits    int64  `json:"five_hour_credits" binding:"min=0"`
			WeeklyCredits      int64  `json:"weekly_credits" binding:"min=0"`
			MonthlyCredits     int64  `json:"monthly_credits" binding:"min=0"`
			RateLimitTPS       int64  `json:"rate_limit_tps" binding:"min=0"`
			RateLimitRPM       int64  `json:"rate_limit_rpm" binding:"min=0"`
			RateLimitTPM       int64  `json:"rate_limit_tpm" binding:"min=0"`
			Concurrency        int64  `json:"concurrency_limit" binding:"min=0"`
			OverflowPolicy     string `json:"overflow_policy" binding:"omitempty,oneof=reject downgrade organizational_pool booster"`
		} `json:"seat_templates" binding:"omitempty,dive"`
		Reason    string `json:"reason" binding:"required,max=256"`
		Immediate bool   `json:"immediate"`
	}{}
	if err := c.ShouldBindJSON(&request); err != nil {
		errorResponse(c, http.StatusBadRequest, "invalid plan version request")
		return governance.PlanVersionInput{}, false
	}
	if request.PeriodType == "" {
		request.PeriodType = "monthly"
	}
	if request.OverflowPolicy == "" {
		request.OverflowPolicy = "reject"
	}
	tier := request.Tier
	if tier == "" {
		tier = "standard"
	}
	input := governance.PlanVersionInput{
		PlanID: request.PlanID, BillingMode: request.BillingMode, Tier: tier, PriceCNYMicro: request.PriceCNYMicro,
		PeriodType:   request.PeriodType,
		ValidityDays: request.ValidityDays, BaseCredits: request.BaseCredits, BalanceCredits: request.BalanceCredits,
		OverflowPolicy: request.OverflowPolicy, RateLimitTPS: request.RateLimitTPS, RateLimitRPM: request.RateLimitRPM,
		RateLimitTPM: request.RateLimitTPM, Concurrency: request.Concurrency, Models: request.Models,
		Reason: request.Reason, Immediate: request.Immediate,
	}
	for _, seat := range request.SeatTemplates {
		overflow := seat.OverflowPolicy
		if overflow == "" {
			overflow = "reject"
		}
		input.SeatTemplates = append(input.SeatTemplates, governance.PlanVersionSeatTemplate{
			SeatType: seat.SeatType, SceneRatioSelector: seat.SceneRatioSelector, FiveHourCredits: seat.FiveHourCredits,
			WeeklyCredits: seat.WeeklyCredits, MonthlyCredits: seat.MonthlyCredits, RateLimitTPS: seat.RateLimitTPS,
			RateLimitRPM: seat.RateLimitRPM, RateLimitTPM: seat.RateLimitTPM, ConcurrencyLimit: seat.Concurrency,
			OverflowPolicy: overflow,
		})
	}
	return input, true
}

func createPlan(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Code           string   `json:"code" binding:"required,min=2,max=64"`
			Name           string   `json:"name" binding:"required,max=128"`
			Description    string   `json:"description" binding:"omitempty,max=512"`
			BillingMode    string   `json:"billing_mode" binding:"required,oneof=balance period seat hybrid api coding_plan token_plan"`
			Tier           string   `json:"tier" binding:"omitempty,oneof=basic standard advanced flagship"`
			PriceCNYMicro  int64    `json:"price_cny_micro" binding:"min=0"`
			PeriodType     string   `json:"period_type" binding:"omitempty,oneof=monthly quarterly yearly custom"`
			ValidityDays   *int64   `json:"validity_days" binding:"omitempty,min=1,max=36500"`
			BaseCredits    int64    `json:"base_credits" binding:"min=0"`
			BalanceCredits int64    `json:"balance_credits" binding:"min=0"`
			OverflowPolicy string   `json:"overflow_policy" binding:"omitempty,oneof=reject downgrade organizational_pool booster"`
			RateLimitTPS   int64    `json:"rate_limit_tps" binding:"min=0"`
			RateLimitRPM   int64    `json:"rate_limit_rpm" binding:"min=0"`
			RateLimitTPM   int64    `json:"rate_limit_tpm" binding:"min=0"`
			Concurrency    int64    `json:"concurrency_limit" binding:"min=0"`
			Models         []string `json:"models" binding:"omitempty,dive,max=64"`
			Reason         string   `json:"reason" binding:"required,max=256"`
			Immediate      bool     `json:"immediate"`
			SeatTemplates  []struct {
				SeatType           string `json:"seat_type" binding:"required,oneof=api coding_plan token_plan"`
				SceneRatioSelector string `json:"scene_ratio_selector" binding:"omitempty,max=64"`
				FiveHourCredits    int64  `json:"five_hour_credits" binding:"min=0"`
				WeeklyCredits      int64  `json:"weekly_credits" binding:"min=0"`
				MonthlyCredits     int64  `json:"monthly_credits" binding:"min=0"`
				RateLimitTPS       int64  `json:"rate_limit_tps" binding:"min=0"`
				RateLimitRPM       int64  `json:"rate_limit_rpm" binding:"min=0"`
				RateLimitTPM       int64  `json:"rate_limit_tpm" binding:"min=0"`
				Concurrency        int64  `json:"concurrency_limit" binding:"min=0"`
				OverflowPolicy     string `json:"overflow_policy" binding:"omitempty,oneof=reject downgrade organizational_pool booster"`
			} `json:"seat_templates" binding:"omitempty,dive"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid plan request")
			return
		}
		if request.PeriodType == "" {
			request.PeriodType = "monthly"
		}
		if request.OverflowPolicy == "" {
			request.OverflowPolicy = "reject"
		}
		tier := request.Tier
		if tier == "" {
			tier = "standard"
		}
		input := governance.PlanVersionInput{
			BillingMode: request.BillingMode, Tier: tier, PriceCNYMicro: request.PriceCNYMicro,
			PeriodType: request.PeriodType, ValidityDays: request.ValidityDays,
			BaseCredits: request.BaseCredits, BalanceCredits: request.BalanceCredits, OverflowPolicy: request.OverflowPolicy,
			RateLimitTPS: request.RateLimitTPS, RateLimitRPM: request.RateLimitRPM, RateLimitTPM: request.RateLimitTPM,
			Concurrency: request.Concurrency, Models: request.Models, Reason: request.Reason,
			Immediate: request.Immediate,
		}
		for _, seat := range request.SeatTemplates {
			overflow := seat.OverflowPolicy
			if overflow == "" {
				overflow = "reject"
			}
			input.SeatTemplates = append(input.SeatTemplates, governance.PlanVersionSeatTemplate{
				SeatType: seat.SeatType, SceneRatioSelector: seat.SceneRatioSelector, FiveHourCredits: seat.FiveHourCredits,
				WeeklyCredits: seat.WeeklyCredits, MonthlyCredits: seat.MonthlyCredits, RateLimitTPS: seat.RateLimitTPS,
				RateLimitRPM: seat.RateLimitRPM, RateLimitTPM: seat.RateLimitTPM, ConcurrencyLimit: seat.Concurrency,
				OverflowPolicy: overflow,
			})
		}
		if request.Immediate && request.BillingMode != "coding_plan" && request.BillingMode != "token_plan" {
			errorResponse(c, http.StatusBadRequest, "immediate plan creation is only supported for coding_plan and token_plan")
			return
		}
		session := current(c)
		input.CreatedBy = session.User.ID
		item, err := store.CreatePlan(c.Request.Context(), request.Code, request.Name, request.Description, request.BillingMode, tier, input)
		if err != nil {
			errorResponse(c, http.StatusConflict, "create plan failed")
			return
		}
		auditOperation(auditStore, session, "plan", item.PlanID, "create", map[string]any{"code": request.Code, "version_id": item.ID, "immediate": request.Immediate})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func createPlanVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid plan id")
			return
		}
		input, ok := parsePlanVersionRequest(c)
		if !ok {
			return
		}
		input.PlanID = id
		input.CreatedBy = current(c).User.ID
		if input.Immediate && input.BillingMode != "coding_plan" && input.BillingMode != "token_plan" {
			errorResponse(c, http.StatusBadRequest, "immediate plan versions are only supported for coding_plan and token_plan")
			return
		}
		session := current(c)
		var item governance.PlanVersion
		if input.Immediate {
			item, err = store.CreatePlanVersionImmediate(c.Request.Context(), input)
		} else {
			item, err = store.CreatePlanVersion(c.Request.Context(), input)
		}
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "create plan version failed")
			return
		}
		auditOperation(auditStore, session, "plan_version", item.ID, "create", map[string]any{"plan_id": id, "immediate": input.Immediate})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func approvePlanVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid plan version id")
			return
		}
		session := current(c)
		item, err := store.ApprovePlanVersion(c.Request.Context(), id, session.User.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "plan version requires a different approver")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "approve plan version failed")
			return
		}
		auditOperation(auditStore, session, "plan_version", item.ID, "approve", map[string]any{"plan_id": item.PlanID})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func publishPlanVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid plan version id")
			return
		}
		session := current(c)
		item, err := store.PublishPlanVersion(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "plan version must be approved")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "publish plan version failed")
			return
		}
		auditOperation(auditStore, session, "plan_version", item.ID, "publish", map[string]any{"plan_id": item.PlanID})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func disablePlan(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid plan id")
			return
		}
		session := current(c)
		item, err := store.DisablePlan(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "plan not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "disable plan failed")
			return
		}
		auditOperation(auditStore, session, "plan", item.ID, "disable", nil)
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func channels(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListChannels(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load channels failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func routingRules(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListRoutingRules(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load routing rules failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func configVersions(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListConfigVersions(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load config versions failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createConfigVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Name    string `json:"name" binding:"required,max=128"`
			Payload any    `json:"payload" binding:"required"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		item, err := store.CreateConfigVersion(c.Request.Context(), session.User.ID, request.Name, request.Payload)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "create config version failed")
			return
		}
		auditOperation(auditStore, session, "config_version", item.ID, "create", map[string]any{"name": item.Name})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func approveConfigVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid config version id")
			return
		}
		session := current(c)
		item, err := store.ApproveConfigVersion(c.Request.Context(), id, session.User.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "config version requires a different approver")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "approve config version failed")
			return
		}
		auditOperation(auditStore, session, "config_version", item.ID, "approve", nil)
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func releaseConfigVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid config version id")
			return
		}
		request := struct {
			EffectiveAt string `json:"effective_at" binding:"omitempty,datetime=2006-01-02T15:04:05Z07:00"`
		}{}
		var effectiveAt *time.Time
		if c.Request.ContentLength > 0 {
			if err := c.ShouldBindJSON(&request); err != nil {
				errorResponse(c, http.StatusBadRequest, "invalid request")
				return
			}
			if request.EffectiveAt != "" {
				parsed, err := time.Parse(time.RFC3339, request.EffectiveAt)
				if err != nil {
					errorResponse(c, http.StatusBadRequest, "invalid effective_at")
					return
				}
				effectiveAt = &parsed
			}
		}
		session := current(c)
		item, err := store.ReleaseConfigVersion(c.Request.Context(), id, effectiveAt)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "config version must be approved")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "release config version failed")
			return
		}
		auditOperation(auditStore, session, "config_version", item.ID, "release", map[string]any{"effective_at": item.EffectiveAt})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func rollbackConfigVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid config version id")
			return
		}
		session := current(c)
		item, err := store.RollbackConfigVersion(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "config version must be released")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "rollback config version failed")
			return
		}
		auditOperation(auditStore, session, "config_version", item.ID, "rollback", nil)
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func reconciliationRuns(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListReconciliationRuns(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load reconciliation runs failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createReconciliationRun(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		from, until, ok := parseTimeRange(c)
		if !ok {
			return
		}
		if from.IsZero() {
			from = time.Now().UTC().AddDate(0, 0, -1)
		}
		if until.IsZero() {
			until = time.Now().UTC()
		}
		session := current(c)
		item, err := store.CreateReconciliationRun(c.Request.Context(), from, until)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "create reconciliation run failed")
			return
		}
		auditOperation(auditStore, session, "reconciliation_run", item.ID, "run", map[string]any{"differences": item.DifferenceCount})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func reconciliationDifferences(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid reconciliation run id")
			return
		}
		items, err := store.ListReconciliationDifferences(c.Request.Context(), id)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load reconciliation differences failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func approveDifference(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid difference id")
			return
		}
		request := struct {
			Reason string `json:"reason" binding:"required,max=256"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		if err := store.ApproveReconciliationDifference(c.Request.Context(), id, session.User.ID, request.Reason); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "difference not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "approve difference failed")
			return
		}
		auditOperation(auditStore, session, "reconciliation_difference", id, "approve", map[string]any{"reason": request.Reason})
		c.Status(http.StatusNoContent)
	}
}

func resolveDifference(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid difference id")
			return
		}
		request := struct {
			Status string `json:"status" binding:"required,oneof=auto_fixed manual_confirmed"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		item, err := store.ResolveReconciliationDifference(c.Request.Context(), id, session.User.ID, request.Status)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "difference already resolved")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "resolve difference failed")
			return
		}
		auditOperation(auditStore, session, "reconciliation_difference", item.ID, "resolve", map[string]any{"status": item.Status})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func reverseDifference(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid difference id")
			return
		}
		session := current(c)
		item, err := store.ReverseReconciliationDifference(c.Request.Context(), id, session.User.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "difference already resolved")
				return
			}
			if err.Error() == "reversal approval required" {
				errorResponse(c, http.StatusForbidden, "reversal approval required")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "reverse difference failed")
			return
		}
		auditOperation(auditStore, session, "reconciliation_difference", item.ID, "reverse", nil)
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func riskControls(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListRiskControls(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load risk controls failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func applyRiskControl(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			OrgID    int64  `json:"org_id" binding:"required"`
			RuleName string `json:"rule_name" binding:"required,max=64"`
			Action   string `json:"action" binding:"required,oneof=restrict pause release"`
			Reason   string `json:"reason" binding:"required,max=256"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid request")
			return
		}
		session := current(c)
		item, err := store.ApplyRiskControl(c.Request.Context(), request.OrgID, request.RuleName, request.Action, request.Reason, session.User.ID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "apply risk control failed")
			return
		}
		auditOperation(auditStore, session, "risk_control", item.ID, "apply", map[string]any{"action": item.Action, "org_id": item.OrgID})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func removeRiskControl(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid risk control id")
			return
		}
		session := current(c)
		if err := store.RemoveRiskControl(c.Request.Context(), id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "risk control not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "remove risk control failed")
			return
		}
		auditOperation(auditStore, session, "risk_control", id, "remove", nil)
		c.Status(http.StatusNoContent)
	}
}

func operationsMetrics(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		rangeHours := 24
		if value := c.Query("hours"); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > 720 {
				errorResponse(c, http.StatusBadRequest, "invalid hours")
				return
			}
			rangeHours = parsed
		}
		item, err := store.OperationsMetrics(c.Request.Context(), time.Now().UTC().Add(time.Duration(-rangeHours)*time.Hour))
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load operations metrics failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func ratioVersions(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.DefaultQuery("org_id", "0"), 10, 64)
		if err != nil || orgID < 0 {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		items, err := store.ListRatioVersions(c.Request.Context(), c.Query("scope"), c.Query("status"), orgID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load ratio versions failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createRatioVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			ScopeType   string     `json:"scope_type" binding:"required,oneof=global model org plan seat scene ability"`
			Selector    string     `json:"selector" binding:"omitempty,max=128"`
			OrgID       int64      `json:"org_id" binding:"omitempty,min=1"`
			RatioMicro  int64      `json:"ratio_micro" binding:"required,min=1,max=100000000000"`
			EffectiveAt *time.Time `json:"effective_at"`
			ExpiresAt   *time.Time `json:"expires_at"`
			Reason      string     `json:"reason" binding:"required,max=256"`
			Remark      string     `json:"remark" binding:"omitempty,max=256"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio version request")
			return
		}
		if request.Selector == "" {
			request.Selector = "*"
		}
		if request.ScopeType == "global" && request.Selector != "*" {
			errorResponse(c, http.StatusBadRequest, "global ratio selector must be *")
			return
		}
		var orgID *int64
		if request.ScopeType == "org" {
			if request.OrgID == 0 {
				errorResponse(c, http.StatusBadRequest, "org ratio requires organization id")
				return
			}
			orgID = &request.OrgID
		} else if request.OrgID != 0 {
			errorResponse(c, http.StatusBadRequest, "organization id is only valid for org scope")
			return
		}
		effectiveAt := time.Now().UTC()
		if request.EffectiveAt != nil {
			effectiveAt = request.EffectiveAt.UTC()
		}
		session := current(c)
		item, err := store.CreateRatioVersion(c.Request.Context(), governance.RatioVersionInput{
			ScopeType: request.ScopeType, Selector: request.Selector, OrgID: orgID,
			RatioMicro: request.RatioMicro, EffectiveAt: effectiveAt, ExpiresAt: request.ExpiresAt,
			Reason: request.Reason, Remark: request.Remark, CreatedBy: session.User.ID,
		})
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "create ratio version failed")
			return
		}
		auditOperation(auditStore, session, "ratio_version", item.ID, "create", map[string]any{
			"version": item.Version, "scope_type": item.ScopeType, "selector": item.Selector, "ratio_micro": item.RatioMicro,
		})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func approveRatioVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio version id")
			return
		}
		session := current(c)
		item, err := store.ApproveRatioVersion(c.Request.Context(), id, session.User.ID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "ratio version requires a different approver")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "approve ratio version failed")
			return
		}
		auditOperation(auditStore, session, "ratio_version", item.ID, "approve", map[string]any{"version": item.Version})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func publishRatioVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio version id")
			return
		}
		session := current(c)
		item, err := store.PublishRatioVersion(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "ratio version must be approved")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "publish ratio version failed")
			return
		}
		auditOperation(auditStore, session, "ratio_version", item.ID, "publish", map[string]any{
			"version": item.Version, "scope_type": item.ScopeType, "selector": item.Selector, "ratio_micro": item.RatioMicro,
		})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func disableRatioVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio version id")
			return
		}
		session := current(c)
		item, err := store.DisableRatioVersion(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "ratio version must be active")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "disable ratio version failed")
			return
		}
		auditOperation(auditStore, session, "ratio_version", item.ID, "disable", map[string]any{"version": item.Version})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func rollbackRatioVersion(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio version id")
			return
		}
		session := current(c)
		item, err := store.RollbackRatioVersion(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusConflict, "ratio version must be active")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "rollback ratio version failed")
			return
		}
		auditOperation(auditStore, session, "ratio_version", item.ID, "rollback", map[string]any{"version": item.Version})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func ratioScheduleList(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListRatioSchedules(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load ratio schedules failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func parseRatioScheduleRequest(c *gin.Context) (governance.RatioScheduleInput, bool) {
	request := struct {
		Name        string     `json:"name" binding:"required,max=128"`
		ScopeType   string     `json:"scope_type" binding:"required,oneof=global org"`
		OrgID       int64      `json:"org_id" binding:"omitempty,min=1"`
		Scene       string     `json:"scene" binding:"required,max=64"`
		Timezone    string     `json:"timezone" binding:"required,max=64"`
		DaysOfWeek  []int      `json:"days_of_week" binding:"required,min=1,max=7,dive,min=0,max=6"`
		StartTime   string     `json:"start_time" binding:"required"`
		EndTime     string     `json:"end_time" binding:"required"`
		Priority    int64      `json:"priority" binding:"required,min=1"`
		EffectiveAt *time.Time `json:"effective_at"`
		ExpiresAt   *time.Time `json:"expires_at"`
		CalendarIDs []int64    `json:"calendar_ids" binding:"omitempty,dive,min=1"`
	}{}
	if err := c.ShouldBindJSON(&request); err != nil {
		errorResponse(c, http.StatusBadRequest, "invalid ratio schedule request")
		return governance.RatioScheduleInput{}, false
	}
	if _, err := time.LoadLocation(request.Timezone); err != nil {
		errorResponse(c, http.StatusBadRequest, "invalid timezone")
		return governance.RatioScheduleInput{}, false
	}
	for _, value := range request.StartTime + request.EndTime {
		if !(value >= '0' && value <= '9' || value == ':') {
			errorResponse(c, http.StatusBadRequest, "invalid time format")
			return governance.RatioScheduleInput{}, false
		}
	}
	var orgID *int64
	if request.ScopeType == "org" {
		if request.OrgID == 0 {
			errorResponse(c, http.StatusBadRequest, "org schedule requires organization id")
			return governance.RatioScheduleInput{}, false
		}
		orgID = &request.OrgID
	} else if request.OrgID != 0 {
		errorResponse(c, http.StatusBadRequest, "organization id is only valid for org scope")
		return governance.RatioScheduleInput{}, false
	}
	if request.EffectiveAt != nil && request.ExpiresAt != nil && !request.ExpiresAt.After(*request.EffectiveAt) {
		errorResponse(c, http.StatusBadRequest, "expires_at must be after effective_at")
		return governance.RatioScheduleInput{}, false
	}
	return governance.RatioScheduleInput{
		Name: request.Name, ScopeType: request.ScopeType, OrgID: orgID, Scene: request.Scene,
		Timezone: request.Timezone, DaysOfWeek: request.DaysOfWeek, StartTime: request.StartTime,
		EndTime: request.EndTime, Priority: request.Priority, EffectiveAt: request.EffectiveAt,
		ExpiresAt: request.ExpiresAt, CalendarIDs: request.CalendarIDs,
	}, true
}

func createRatioSchedule(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		input, ok := parseRatioScheduleRequest(c)
		if !ok {
			return
		}
		session := current(c)
		item, err := store.CreateRatioSchedule(c.Request.Context(), input)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "create ratio schedule failed")
			return
		}
		auditOperation(auditStore, session, "ratio_schedule", item.ID, "create", map[string]any{
			"name": item.Name, "scene": item.Scene, "timezone": item.Timezone, "calendar_ids": item.CalendarIDs,
		})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func updateRatioSchedule(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio schedule id")
			return
		}
		input, ok := parseRatioScheduleRequest(c)
		if !ok {
			return
		}
		session := current(c)
		item, err := store.UpdateRatioSchedule(c.Request.Context(), id, input)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "ratio schedule not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "update ratio schedule failed")
			return
		}
		auditOperation(auditStore, session, "ratio_schedule", item.ID, "update", map[string]any{
			"name": item.Name, "scene": item.Scene, "timezone": item.Timezone, "calendar_ids": item.CalendarIDs,
		})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func setRatioScheduleStatus(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio schedule id")
			return
		}
		request := struct {
			Status string `json:"status" binding:"required,oneof=active disabled"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ratio schedule status")
			return
		}
		session := current(c)
		item, err := store.SetRatioScheduleStatus(c.Request.Context(), id, request.Status)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "ratio schedule not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "update ratio schedule status failed")
			return
		}
		auditOperation(auditStore, session, "ratio_schedule", item.ID, "update_status", map[string]any{"status": item.Status})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func holidayCalendarList(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListHolidayCalendars(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load holiday calendars failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createHolidayCalendar(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Code     string `json:"code" binding:"required,max=64"`
			Name     string `json:"name" binding:"required,max=128"`
			Timezone string `json:"timezone" binding:"required,max=64"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid holiday calendar request")
			return
		}
		if _, err := time.LoadLocation(request.Timezone); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid timezone")
			return
		}
		session := current(c)
		item, err := store.CreateHolidayCalendar(c.Request.Context(), request.Code, request.Name, request.Timezone)
		if err != nil {
			errorResponse(c, http.StatusConflict, "holiday calendar already exists")
			return
		}
		auditOperation(auditStore, session, "holiday_calendar", item.ID, "create", map[string]any{"code": item.Code})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func holidayDateList(store *governance.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid holiday calendar id")
			return
		}
		items, err := store.ListHolidayDates(c.Request.Context(), id)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load holiday dates failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func importHolidayDates(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid holiday calendar id")
			return
		}
		request := struct {
			Dates []struct {
				Date    string `json:"date" binding:"required,datetime=2006-01-02"`
				DayType string `json:"day_type" binding:"required,oneof=holiday working_day"`
				Name    string `json:"name" binding:"omitempty,max=128"`
			} `json:"dates" binding:"required,min=1,max=2000,dive"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid holiday dates request")
			return
		}
		dates := make([]governance.HolidayDate, len(request.Dates))
		for index, item := range request.Dates {
			dates[index] = governance.HolidayDate{CalendarID: id, Date: item.Date, DayType: item.DayType, Name: item.Name}
		}
		session := current(c)
		count, err := store.ImportHolidayDates(c.Request.Context(), id, dates)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "import holiday dates failed")
			return
		}
		auditOperation(auditStore, session, "holiday_calendar", id, "import_dates", map[string]any{"count": count})
		c.JSON(http.StatusOK, gin.H{"imported": count})
	}
}

func deleteHolidayDate(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid holiday calendar id")
			return
		}
		date := c.Param("date")
		if _, err := time.Parse("2006-01-02", date); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid holiday date")
			return
		}
		session := current(c)
		if err := store.DeleteHolidayDate(c.Request.Context(), id, date); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				errorResponse(c, http.StatusNotFound, "holiday date not found")
				return
			}
			errorResponse(c, http.StatusInternalServerError, "delete holiday date failed")
			return
		}
		auditOperation(auditStore, session, "holiday_calendar", id, "delete_date", map[string]any{"date": date})
		c.JSON(http.StatusOK, gin.H{"deleted": date})
	}
}

func setOrgIPWhitelist(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		request := struct {
			CIDRs []string `json:"cidrs" binding:"required,max=100,dive,max=64"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid ip whitelist request")
			return
		}
		for _, cidr := range request.CIDRs {
			if !validIPOrCIDR(cidr) {
				errorResponse(c, http.StatusBadRequest, "invalid ip or cidr: "+cidr)
				return
			}
		}
		session := current(c)
		if err := store.SetOrgIPWhitelist(c.Request.Context(), orgID, request.CIDRs); err != nil {
			errorResponse(c, http.StatusInternalServerError, "update ip whitelist failed")
			return
		}
		auditOperation(auditStore, session, "organization", orgID, "update_ip_whitelist", map[string]any{"cidrs": request.CIDRs})
		c.JSON(http.StatusOK, gin.H{"cidrs": request.CIDRs})
	}
}

func validIPOrCIDR(value string) bool {
	if strings.Contains(value, "/") {
		_, _, err := net.ParseCIDR(value)
		return err == nil
	}
	return net.ParseIP(strings.TrimSpace(value)) != nil
}

func setOrgAdmin(store *governance.Store, auditStore *identity.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		orgID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization id")
			return
		}
		request := struct {
			Email string `json:"email" binding:"required,email,max=255"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid organization admin request")
			return
		}
		session := current(c)
		item, err := store.SetOrgAdminByEmail(c.Request.Context(), orgID, request.Email)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				errorResponse(c, http.StatusNotFound, err.Error())
				return
			}
			errorResponse(c, http.StatusInternalServerError, "update organization admin failed")
			return
		}
		auditOperation(auditStore, session, "organization", orgID, "set_admin", map[string]any{"email": item.Email, "user_id": item.UserID})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}
