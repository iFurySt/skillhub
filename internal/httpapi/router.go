package httpapi

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ifuryst/skillhub/internal/domain"
	"github.com/ifuryst/skillhub/internal/service"
)

//go:embed embed/*
var embeddedFiles embed.FS

type Handler struct {
	skills *service.SkillService
	auth   AuthConfig
}

type AuthConfig struct {
	Enabled     bool
	ReadTokens  []string
	WriteTokens []string
}

func NewRouter(skillService *service.SkillService, auth AuthConfig) (*gin.Engine, error) {
	handler := &Handler{skills: skillService, auth: auth}
	router := gin.New()
	router.Use(gin.Recovery(), gin.Logger())

	subFS, err := fs.Sub(embeddedFiles, "embed")
	if err != nil {
		return nil, err
	}
	indexHTML, err := fs.ReadFile(subFS, "index.html")
	if err != nil {
		return nil, err
	}

	router.GET("/", func(c *gin.Context) {
		c.Data(200, "text/html; charset=utf-8", indexHTML)
	})
	router.GET("/healthz", handler.healthz)

	api := router.Group("/api/v1")
	api.GET("/skills", handler.requireAuth("read"), handler.listSkills)
	api.POST("/skills", handler.requireAuth("write"), handler.createSkill)
	api.POST("/skills/upload", handler.requireAuth("write"), handler.uploadSkill)
	api.GET("/skills/:slug", handler.requireAuth("read"), handler.getSkill)
	api.PUT("/skills/:slug", handler.requireAuth("write"), handler.updateSkill)
	api.DELETE("/skills/:slug", handler.requireAuth("write"), handler.deleteSkill)
	api.GET("/skills/:slug/manifest", handler.requireAuth("read"), handler.getManifest)
	api.GET("/skills/:slug/archive", handler.requireAuth("read"), handler.downloadArchive)

	return router, nil
}

func (h *Handler) requireAuth(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.auth.Enabled {
			c.Next()
			return
		}
		token := bearerToken(c.GetHeader("Authorization"))
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authorization required"})
			return
		}
		if !containsToken(h.tokensForScope(scope), token) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "invalid token"})
			return
		}
		c.Next()
	}
}

func (h *Handler) tokensForScope(scope string) []string {
	if strings.EqualFold(scope, "write") {
		return h.auth.WriteTokens
	}
	return h.auth.ReadTokens
}

func bearerToken(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < 8 {
		return ""
	}
	if !strings.EqualFold(value[:7], "bearer ") {
		return ""
	}
	return strings.TrimSpace(value[7:])
}

func containsToken(items []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, item := range items {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
}

func (h *Handler) listSkills(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	items, err := h.skills.List(c.Request.Context(), c.Query("query"), parseTagsQuery(c), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}

func parseTagsQuery(c *gin.Context) []string {
	tags := make([]string, 0)
	for _, value := range c.QueryArray("tag") {
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				tags = append(tags, item)
			}
		}
	}
	if value := strings.TrimSpace(c.Query("tags")); value != "" {
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				tags = append(tags, item)
			}
		}
	}
	return tags
}

func (h *Handler) createSkill(c *gin.Context) {
	var input domain.SkillInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	skill, err := h.skills.Create(c.Request.Context(), input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, skill)
}

func (h *Handler) getSkill(c *gin.Context) {
	skill, err := h.skills.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		status := http.StatusInternalServerError
		if service.IsNotFound(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, skill)
}

func (h *Handler) updateSkill(c *gin.Context) {
	var input domain.SkillInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	skill, err := h.skills.Update(c.Request.Context(), c.Param("slug"), input)
	if err != nil {
		status := http.StatusBadRequest
		if service.IsNotFound(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, skill)
}

func (h *Handler) deleteSkill(c *gin.Context) {
	if err := h.skills.Delete(c.Request.Context(), c.Param("slug")); err != nil {
		status := http.StatusInternalServerError
		if service.IsNotFound(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) getManifest(c *gin.Context) {
	manifest, err := h.skills.Manifest(c.Request.Context(), c.Param("slug"))
	if err != nil {
		status := http.StatusInternalServerError
		if service.IsNotFound(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, manifest)
}

func (h *Handler) downloadArchive(c *gin.Context) {
	reader, contentType, err := h.skills.Download(c.Request.Context(), c.Param("slug"))
	if err != nil {
		status := http.StatusInternalServerError
		if service.IsNotFound(err) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	defer reader.Close()
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", `attachment; filename="`+c.Param("slug")+`.zip"`)
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, reader)
}

func (h *Handler) uploadSkill(c *gin.Context) {
	var input domain.SkillUploadInput
	if err := c.ShouldBind(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}
	in, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	defer in.Close()
	data, err := io.ReadAll(in)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	skill, err := h.skills.Upload(c.Request.Context(), input, data)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, skill)
}

func (h *Handler) healthz(c *gin.Context) {
	result := h.skills.Health(c.Request.Context())
	statusCode := http.StatusOK
	if result["status"] != "ok" {
		statusCode = http.StatusServiceUnavailable
	}
	c.JSON(statusCode, result)
}
