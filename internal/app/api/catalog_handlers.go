package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"business-token-api/internal/identity"
	"business-token-api/internal/modelcatalog"
	"business-token-api/internal/pricing"
)

var catalogAuditStore *identity.Store

func registerCatalogRoutes(group *gin.RouterGroup, store *modelcatalog.Store, auditStore *identity.Store) {
	if store == nil {
		return
	}
	catalogAuditStore = auditStore
	admin := group.Group("/admin")
	admin.GET("/models", requirePermission("operations:model:read"), catalogModels(store))
	admin.POST("/models", requirePermission("operations:model:write"), createCatalogModel(store))
	admin.GET("/models/:id", requirePermission("operations:model:read"), catalogModel(store))
	admin.PATCH("/models/:id", requirePermission("operations:model:write"), updateCatalogModel(store))
	admin.GET("/models/:id/bindings", requirePermission("operations:model:read"), catalogBindings(store))
	admin.POST("/models/:id/bindings", requirePermission("operations:model:write"), createCatalogBinding(store))
	admin.PATCH("/model-bindings/:bindingId", requirePermission("operations:model:write"), updateCatalogBinding(store))
	admin.GET("/channels", requirePermission("operations:model:read"), catalogChannels(store))
	admin.POST("/channels", requirePermission("operations:model:write"), createCatalogChannel(store))
	admin.PATCH("/channels/:id", requirePermission("operations:model:write"), updateCatalogChannel(store))
	admin.GET("/models/:id/price-versions", requirePermission("operations:price:read"), catalogPriceVersions(store))
	admin.POST("/models/:id/price-versions", requirePermission("operations:price:submit"), createCatalogPriceVersion(store))
	admin.POST("/models/:id/price-versions/:versionId/publish", requirePermission("operations:price:publish"), publishCatalogPriceVersion(store))
}

func catalogModels(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListModels(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load models failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func resolveModel(store *modelcatalog.Store, c *gin.Context) (modelcatalog.Model, bool) {
	value := c.Param("id")
	if id, parseErr := strconv.ParseInt(value, 10, 64); parseErr == nil {
		item, err := store.GetModelByID(c.Request.Context(), id)
		if respondCatalogError(c, err, "model") {
			return modelcatalog.Model{}, false
		}
		return item, true
	}
	item, err := store.GetModel(c.Request.Context(), value)
	if respondCatalogError(c, err, "model") {
		return modelcatalog.Model{}, false
	}
	return item, true
}

func respondCatalogError(c *gin.Context, err error, resource string) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, modelcatalog.ErrNotFound) {
		errorResponse(c, http.StatusNotFound, resource+" not found")
		return true
	}
	if errors.Is(err, modelcatalog.ErrInvalid) {
		errorResponse(c, http.StatusBadRequest, "invalid "+resource+" request")
		return true
	}
	if errors.Is(err, modelcatalog.ErrDuplicate) {
		errorResponse(c, http.StatusConflict, resource+" already exists")
		return true
	}
	errorResponse(c, http.StatusInternalServerError, "save "+resource+" failed")
	return true
}

func catalogModel(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func createCatalogModel(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			ModelID     string   `json:"model_id" binding:"required,max=128"`
			DisplayName string   `json:"display_name" binding:"omitempty,max=160"`
			Protocols   []string `json:"protocols" binding:"required"`
			Status      string   `json:"status" binding:"omitempty,oneof=active disabled"`
			Bindings    []struct {
				ChannelID       int64    `json:"channel_id" binding:"required"`
				UpstreamModelID string   `json:"upstream_model_id" binding:"required,max=160"`
				Protocols       []string `json:"protocols" binding:"required"`
				RatioMicro      int64    `json:"ratio_micro" binding:"omitempty,min=1"`
				Priority        int      `json:"priority" binding:"omitempty,min=1"`
				Weight          int      `json:"weight" binding:"omitempty,min=0,max=10000"`
				Status          string   `json:"status" binding:"omitempty,oneof=active disabled"`
			} `json:"bindings"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid model request")
			return
		}
		input := modelcatalog.CreateModelInput{ModelID: request.ModelID, DisplayName: request.DisplayName,
			Protocols: request.Protocols, Status: request.Status}
		for _, item := range request.Bindings {
			input.Bindings = append(input.Bindings, modelcatalog.CreateBindingInput{
				ChannelID: item.ChannelID, UpstreamModelID: item.UpstreamModelID, Protocols: item.Protocols,
				RatioMicro: item.RatioMicro, Priority: item.Priority, Weight: item.Weight, Status: item.Status})
		}
		item, err := store.CreateModel(c.Request.Context(), input)
		if respondCatalogError(c, err, "model") {
			return
		}
		session := current(c)
		auditOperation(catalogAuditStore, session, "model", item.ID, "create", gin.H{"model_id": item.ModelID})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func updateCatalogModel(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			DisplayName *string   `json:"display_name"`
			Protocols   *[]string `json:"protocols"`
			Status      *string   `json:"status" binding:"omitempty,oneof=active disabled"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid model request")
			return
		}
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		updated, err := store.UpdateModel(c.Request.Context(), item.ModelID, modelcatalog.UpdateModelInput{
			DisplayName: request.DisplayName, Protocols: request.Protocols, Status: request.Status})
		if respondCatalogError(c, err, "model") {
			return
		}
		auditOperation(catalogAuditStore, current(c), "model", updated.ID, "update", gin.H{"model_id": updated.ModelID})
		c.JSON(http.StatusOK, gin.H{"item": updated})
	}
}

func catalogBindings(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": item.Bindings})
	}
}

func createCatalogBinding(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			ChannelID       int64    `json:"channel_id" binding:"required"`
			UpstreamModelID string   `json:"upstream_model_id" binding:"required,max=160"`
			Protocols       []string `json:"protocols" binding:"required"`
			RatioMicro      int64    `json:"ratio_micro" binding:"omitempty,min=1"`
			Priority        int      `json:"priority" binding:"omitempty,min=1"`
			Weight          int      `json:"weight" binding:"omitempty,min=0,max=10000"`
			Status          string   `json:"status" binding:"omitempty,oneof=active disabled"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid binding request")
			return
		}
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		binding, err := store.CreateBinding(c.Request.Context(), item.ModelID, modelcatalog.CreateBindingInput{
			ChannelID: request.ChannelID, UpstreamModelID: request.UpstreamModelID, Protocols: request.Protocols,
			RatioMicro: request.RatioMicro, Priority: request.Priority, Weight: request.Weight, Status: request.Status})
		if respondCatalogError(c, err, "model channel binding") {
			return
		}
		auditOperation(catalogAuditStore, current(c), "model_binding", binding.ID, "create", gin.H{"model_id": item.ModelID})
		c.JSON(http.StatusCreated, gin.H{"item": binding})
	}
}

func updateCatalogBinding(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("bindingId"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid binding id")
			return
		}
		request := struct {
			UpstreamModelID *string   `json:"upstream_model_id"`
			Protocols       *[]string `json:"protocols"`
			RatioMicro      *int64    `json:"ratio_micro" binding:"omitempty,min=1"`
			Priority        *int      `json:"priority" binding:"omitempty,min=1"`
			Weight          *int      `json:"weight" binding:"omitempty,min=0,max=10000"`
			Status          *string   `json:"status" binding:"omitempty,oneof=active disabled"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid binding request")
			return
		}
		item, err := store.UpdateBinding(c.Request.Context(), id, modelcatalog.UpdateBindingInput{
			UpstreamModelID: request.UpstreamModelID, Protocols: request.Protocols, RatioMicro: request.RatioMicro,
			Priority: request.Priority, Weight: request.Weight, Status: request.Status})
		if respondCatalogError(c, err, "model channel binding") {
			return
		}
		auditOperation(catalogAuditStore, current(c), "model_binding", item.ID, "update", gin.H{"ratio_micro": item.RatioMicro})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func catalogChannels(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		items, err := store.ListChannels(c.Request.Context())
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load channels failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createCatalogChannel(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := struct {
			Name    string `json:"name" binding:"required,max=128"`
			Code    string `json:"code" binding:"required,min=2,max=96"`
			BaseURL string `json:"base_url" binding:"required,url"`
			APIKey  string `json:"api_key" binding:"required,min=8"`
			Status  string `json:"status" binding:"omitempty,oneof=active disabled"`
			Region  string `json:"region" binding:"omitempty,max=64"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid channel request")
			return
		}
		item, err := store.CreateChannel(c.Request.Context(), modelcatalog.CreateChannelInput{
			Name: request.Name, Code: strings.ToLower(request.Code), BaseURL: request.BaseURL, APIKey: request.APIKey,
			Status: request.Status, Region: request.Region})
		if respondCatalogError(c, err, "channel") {
			return
		}
		auditOperation(catalogAuditStore, current(c), "channel", item.ID, "create", gin.H{"code": item.Code})
		c.JSON(http.StatusCreated, gin.H{"item": item})
	}
}

func updateCatalogChannel(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid channel id")
			return
		}
		request := struct {
			Name    *string `json:"name" binding:"omitempty,max=128"`
			BaseURL *string `json:"base_url" binding:"omitempty,url"`
			APIKey  *string `json:"api_key" binding:"omitempty,min=8"`
			Status  *string `json:"status" binding:"omitempty,oneof=active disabled"`
			Region  *string `json:"region" binding:"omitempty,max=64"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid channel request")
			return
		}
		item, err := store.UpdateChannel(c.Request.Context(), id, modelcatalog.UpdateChannelInput{
			Name: request.Name, BaseURL: request.BaseURL, APIKey: request.APIKey, Status: request.Status,
			Region: request.Region})
		if respondCatalogError(c, err, "channel") {
			return
		}
		auditOperation(catalogAuditStore, current(c), "channel", item.ID, "update", gin.H{"code": item.Code})
		c.JSON(http.StatusOK, gin.H{"item": item})
	}
}

func catalogPriceVersions(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		items, err := store.ListPriceVersions(c.Request.Context(), item.ModelID)
		if err != nil {
			errorResponse(c, http.StatusInternalServerError, "load price versions failed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
	}
}

func createCatalogPriceVersion(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Prices are authored in CNY per million tokens; credit coefficients in
		// credits per 10k tokens. The server converts both into integer micro units.
		request := struct {
			InputCNYPerMillion      float64    `json:"input_cny_per_million" binding:"min=0"`
			OutputCNYPerMillion     float64    `json:"output_cny_per_million" binding:"min=0"`
			CacheReadCNYPerMillion  float64    `json:"cache_read_cny_per_million" binding:"min=0"`
			CacheWriteCNYPerMillion float64    `json:"cache_write_cny_per_million" binding:"min=0"`
			InputCreditCoeff        float64    `json:"input_credit_coeff" binding:"min=0"`
			CachedInputCreditCoeff  float64    `json:"cached_input_credit_coeff" binding:"min=0"`
			OutputCreditCoeff       float64    `json:"output_credit_coeff" binding:"min=0"`
			Reason                  string     `json:"reason" binding:"required,max=256"`
			EffectiveAt             *time.Time `json:"effective_at"`
		}{}
		if err := c.ShouldBindJSON(&request); err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid price version request")
			return
		}
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		version, err := store.CreatePriceVersion(c.Request.Context(), modelcatalog.CreatePriceInput{
			ModelID:                            item.ModelID,
			InputPriceMicroYuanPerMillion:      pricing.MicroYuanFromCNY(request.InputCNYPerMillion),
			OutputPriceMicroYuanPerMillion:     pricing.MicroYuanFromCNY(request.OutputCNYPerMillion),
			CacheReadPriceMicroYuanPerMillion:  pricing.MicroYuanFromCNY(request.CacheReadCNYPerMillion),
			CacheWritePriceMicroYuanPerMillion: pricing.MicroYuanFromCNY(request.CacheWriteCNYPerMillion),
			InputCreditCoeffMicro:              pricing.CoeffMicroFromFloat(request.InputCreditCoeff),
			CachedInputCreditCoeffMicro:        pricing.CoeffMicroFromFloat(request.CachedInputCreditCoeff),
			OutputCreditCoeffMicro:             pricing.CoeffMicroFromFloat(request.OutputCreditCoeff),
			Reason:                             request.Reason, CreatedBy: current(c).User.ID, EffectiveAt: request.EffectiveAt})
		if respondCatalogError(c, err, "price version") {
			return
		}
		auditOperation(catalogAuditStore, current(c), "price_version", version.ID, "create", gin.H{"model_id": item.ModelID})
		c.JSON(http.StatusCreated, gin.H{"item": version})
	}
}

func publishCatalogPriceVersion(store *modelcatalog.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		versionID, err := strconv.ParseInt(c.Param("versionId"), 10, 64)
		if err != nil {
			errorResponse(c, http.StatusBadRequest, "invalid price version id")
			return
		}
		item, ok := resolveModel(store, c)
		if !ok {
			return
		}
		version, err := store.PublishPriceVersion(c.Request.Context(), versionID)
		if respondCatalogError(c, err, "price version") {
			return
		}
		if version.ModelID != item.ModelID {
			errorResponse(c, http.StatusConflict, "price version does not belong to model")
			return
		}
		auditOperation(catalogAuditStore, current(c), "price_version", version.ID, "publish", gin.H{"model_id": item.ModelID})
		c.JSON(http.StatusOK, gin.H{"item": version})
	}
}
