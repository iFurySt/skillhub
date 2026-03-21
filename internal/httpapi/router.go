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
}

func NewRouter(skillService *service.SkillService) (*gin.Engine, error) {
	handler := &Handler{skills: skillService}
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
	api.GET("/skills", handler.listSkills)
	api.POST("/skills", handler.createSkill)
	api.POST("/skills/upload", handler.uploadSkill)
	api.GET("/skills/:slug", handler.getSkill)
	api.PUT("/skills/:slug", handler.updateSkill)
	api.DELETE("/skills/:slug", handler.deleteSkill)
	api.GET("/skills/:slug/manifest", handler.getManifest)
	api.GET("/skills/:slug/archive", handler.downloadArchive)

	return router, nil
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
