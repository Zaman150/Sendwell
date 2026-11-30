package handler

import (
	"errors"
	"net/http"
	"path"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/app/companydir"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// Sendwell: the company directory lead searches without a location read,
// loaded from an open dataset by an operator in the admin panel.

var errCompanyDirUnavailable = errx.New(errx.ServiceUnavailable, "The company directory is not available on this instance.")

// AdminCompanyDirectory is what the directory holds and the running or last import.
// GET /admin/company-directory
func (h *Handler) AdminCompanyDirectory(c *gin.Context) {
	if h.CompanyDirectory == nil || h.CompanyDirectoryRepo == nil {
		errx.JSON(c, errCompanyDirUnavailable)
		return
	}
	counts, err := h.CompanyDirectoryRepo.Counts(c.Request.Context())
	if err != nil {
		errx.JSON(c, errx.InternalError())
		return
	}
	c.JSON(http.StatusOK, gin.H{"sources": counts, "job": h.CompanyDirectory.Last()})
}

type companyDirImport struct {
	URL     string `json:"url"`
	Source  string `json:"source"`
	Country string `json:"country"`
	Limit   int    `json:"limit"`
}

// AdminImportCompanyDirectory downloads a dataset from a link and imports it in the background.
// POST /admin/company-directory/import
func (h *Handler) AdminImportCompanyDirectory(c *gin.Context) {
	if h.CompanyDirectory == nil {
		errx.JSON(c, errCompanyDirUnavailable)
		return
	}
	var req companyDirImport
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.JSON(c, errx.InvalidBody(err))
		return
	}
	opts, xerr := companyDirOptions(req.Source, req.Country, req.Limit)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	if err := h.CompanyDirectory.StartURL(req.URL, opts); err != nil {
		errx.JSON(c, companyDirErr(err))
		return
	}
	h.auditAdminCompanyImport(c, "url", opts)
	c.JSON(http.StatusAccepted, gin.H{"job": h.CompanyDirectory.Last()})
}

// AdminUploadCompanyDirectory imports an uploaded dataset while the request lasts.
// POST /admin/company-directory/upload (multipart: file, source, country, limit)
func (h *Handler) AdminUploadCompanyDirectory(c *gin.Context) {
	if h.CompanyDirectory == nil {
		errx.JSON(c, errCompanyDirUnavailable)
		return
	}
	limit, _ := strconv.Atoi(c.PostForm("limit"))
	opts, xerr := companyDirOptions(c.PostForm("source"), c.PostForm("country"), limit)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	fh, err := c.FormFile("file")
	if err != nil {
		errx.JSON(c, errx.NewWithIdentifier(errx.BadRequest, "file_required", "Choose the dataset file to upload."))
		return
	}
	f, err := fh.Open()
	if err != nil {
		errx.JSON(c, errx.InternalError())
		return
	}
	defer func() { _ = f.Close() }()
	h.auditAdminCompanyImport(c, "upload", opts)
	res, err := h.CompanyDirectory.RunReader(c.Request.Context(), f, path.Base(fh.Filename), opts)
	if err != nil {
		errx.JSON(c, companyDirErr(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": res, "job": h.CompanyDirectory.Last()})
}

func companyDirOptions(source, country string, limit int) (companydir.Options, *errx.Error) {
	if limit < 0 {
		return companydir.Options{}, errx.NewWithIdentifier(errx.BadRequest, "invalid_limit", "The limit cannot be negative.")
	}
	if len(source) > 40 {
		return companydir.Options{}, errx.NewWithIdentifier(errx.BadRequest, "invalid_source", "Keep the dataset name under 40 characters.")
	}
	return companydir.Options{Source: source, Country: country, Limit: limit}, nil
}

func companyDirErr(err error) *errx.Error {
	if errors.Is(err, companydir.ErrBusy) {
		return errx.NewWithIdentifier(errx.Conflict, "import_running", err.Error())
	}
	var ue *companydir.UserError
	if errors.As(err, &ue) {
		return errx.NewWithIdentifier(errx.BadRequest, "company_import_failed", ue.Msg)
	}
	log.Error().Err(err).Msg("company directory import failed")
	return errx.InternalError()
}

func (h *Handler) auditAdminCompanyImport(c *gin.Context, how string, opts companydir.Options) {
	h.audit(c, models.AuditActionCreate, models.AuditEntityType("company_directory"), nil, map[string]string{"how": how, "source": opts.Source, "country": opts.Country})
}
