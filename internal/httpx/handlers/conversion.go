package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/dramikei/imago/internal/auth"
	"github.com/dramikei/imago/internal/conversion"
	"github.com/dramikei/imago/internal/ent"
	"github.com/dramikei/imago/internal/httpx/dto"
	"github.com/dramikei/imago/internal/httpx/middleware"
	"github.com/dramikei/imago/internal/storage"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ConversionHandler struct {
	svc     *conversion.Service
	storage *storage.Client
}

func NewConversionHandler(svc *conversion.Service, s *storage.Client) *ConversionHandler {
	return &ConversionHandler{svc: svc, storage: s}
}

// Convert godoc
// @Summary      Submit a JPG or PNG for conversion to the opposite format
// @Description  Multipart upload of a single image. Returns a job id you can poll or stream progress for.
// @Tags         conversion
// @Accept       multipart/form-data
// @Produce      json
// @Security     BearerAuth
// @Param        file  formData  file  true  "image file (image/jpeg or image/png)"
// @Success      202  {object}  dto.ConvertResponse
// @Failure      400  {object}  map[string]any
// @Failure      415  {object}  map[string]any
// @Failure      429  {object}  map[string]any
// @Router       /convert [post]
func (h *ConversionHandler) Convert(c *gin.Context) {
	cl := middleware.ClaimsFrom(c)
	f, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing 'file' form field"})
		return
	}
	defer f.Close()
	_ = header

	job, err := h.svc.Submit(c.Request.Context(), cl.UserID, cl.Role, f, c.ContentType())
	switch {
	case errors.Is(err, conversion.ErrUnsupportedType):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": err.Error()})
		return
	case errors.Is(err, conversion.ErrQuotaExceeded):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "daily quota exceeded"})
		return
	case errors.Is(err, conversion.ErrParallelLimit):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "parallel processing limit exceeded"})
		return
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, dto.ConvertResponse{
		JobID:        job.ID.String(),
		Status:       string(job.Status),
		SourceFormat: string(job.SourceFormat),
		TargetFormat: string(job.TargetFormat),
	})
}

// ListJobs godoc
// @Summary      List jobs for the current user (admin sees all)
// @Tags         conversion
// @Produce      json
// @Security     BearerAuth
// @Param        limit  query  int  false  "max rows to return (default 50)"
// @Success      200  {array}  dto.JobResponse
// @Router       /jobs [get]
func (h *ConversionHandler) ListJobs(c *gin.Context) {
	cl := middleware.ClaimsFrom(c)
	limit := 50
	if s := c.Query("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	var userID *uuid.UUID
	if cl.Role != auth.RoleAdmin {
		userID = &cl.UserID
	}
	jobs, err := h.svc.JobsForUser(c.Request.Context(), userID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "list failed"})
		return
	}
	out := make([]dto.JobResponse, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, toJobDTO(j))
	}
	c.JSON(http.StatusOK, out)
}

// GetJob godoc
// @Summary      Fetch a single job's status
// @Tags         conversion
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "job id"
// @Success      200  {object}  dto.JobResponse
// @Router       /jobs/{id} [get]
func (h *ConversionHandler) GetJob(c *gin.Context) {
	cl := middleware.ClaimsFrom(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	if cl.Role != auth.RoleAdmin && job.UserID != cl.UserID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	c.JSON(http.StatusOK, toJobDTO(job))
}

// Download godoc
// @Summary      Stream the converted image
// @Tags         conversion
// @Produce      application/octet-stream
// @Security     BearerAuth
// @Param        id  path  string  true  "job id"
// @Success      200  {file}  binary
// @Router       /jobs/{id}/download [get]
func (h *ConversionHandler) Download(c *gin.Context) {
	cl := middleware.ClaimsFrom(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid job id"})
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	if cl.Role != auth.RoleAdmin && job.UserID != cl.UserID {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if string(job.Status) != "succeeded" {
		c.JSON(http.StatusConflict, gin.H{"error": "job is not complete", "status": string(job.Status)})
		return
	}
	rc, info, err := h.storage.Get(c.Request.Context(), h.storage.BucketConverted(), job.TargetObjectKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "fetch converted"})
		return
	}
	defer rc.Close()

	ct := "application/octet-stream"
	if string(job.TargetFormat) == "jpg" {
		ct = "image/jpeg"
	} else if string(job.TargetFormat) == "png" {
		ct = "image/png"
	}
	c.DataFromReader(http.StatusOK, info.Size, ct, rc, map[string]string{
		"Content-Disposition": `attachment; filename="` + job.ID.String() + "." + string(job.TargetFormat) + `"`,
	})
}

func toJobDTO(j *ent.Job) dto.JobResponse {
	r := dto.JobResponse{
		ID:           j.ID.String(),
		UserID:       j.UserID.String(),
		Status:       string(j.Status),
		SourceFormat: string(j.SourceFormat),
		TargetFormat: string(j.TargetFormat),
		Error:        j.Error,
		CreatedAt:    j.CreatedAt,
		CompletedAt:  j.CompletedAt,
	}
	return r
}
