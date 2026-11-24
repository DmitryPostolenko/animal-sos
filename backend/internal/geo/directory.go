package geo

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/generated/sqlc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

type listPage[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type publicRegion struct {
	ID            pgtype.UUID     `json:"id"`
	Name          string          `json:"name"`
	Polygon       Polygon         `json:"polygon"`
	Enabled       bool            `json:"enabled"`
	Timezone      string          `json:"timezone"`
	OperatorHours json.RawMessage `json:"operator_hours"`
	Locale        string          `json:"locale"`
}

type publicContact struct {
	ID                 pgtype.UUID        `json:"id"`
	RegionID           pgtype.UUID        `json:"region_id"`
	Category           string             `json:"category"`
	Capabilities       []string           `json:"capabilities"`
	OrganizationName   pgtype.Text        `json:"organization_name"`
	Name               string             `json:"name"`
	Phone              pgtype.Text        `json:"phone"`
	URL                pgtype.Text        `json:"url"`
	Hours              json.RawMessage    `json:"hours"`
	VerifiedAt         pgtype.Timestamptz `json:"verified_at"`
	ExpiresAt          pgtype.Timestamptz `json:"expires_at"`
	VerificationStatus string             `json:"verification_status"`
}

func (s *Service) listRegions(c *gin.Context) {
	query, valid := listQuery(c, "limit", "cursor")
	limit, after, pageValid := s.readPage(query, "regions/by-id")
	if !valid || !pageValid {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}
	rows, err := s.queries.ListRegionalCoverage(c.Request.Context(), sqlc.ListRegionalCoverageParams{
		AfterID: after, PageSize: int32(limit + 1),
	})
	if err != nil {
		WriteUnavailable(c)
		return
	}
	page := listPage[publicRegion]{Items: make([]publicRegion, 0, min(len(rows), limit))}
	for _, row := range rows[:min(len(rows), limit)] {
		polygon, err := PolygonFromGeoJSON([]byte(row.Polygon))
		if err != nil {
			WriteUnavailable(c)
			return
		}
		page.Items = append(page.Items, publicRegion{
			ID: row.ID, Name: row.Name, Polygon: polygon, Enabled: row.Enabled,
			Timezone: row.Timezone, OperatorHours: row.OperatorHours, Locale: row.Locale,
		})
	}
	if len(rows) > limit {
		page.NextCursor = s.pageCursor("regions/by-id", rows[limit-1].ID)
	}
	c.JSON(http.StatusOK, page)
}

func (s *Service) listContacts(c *gin.Context) {
	query, valid := listQuery(c, "limit", "cursor", "region_id", "category", "capability")
	region, regionValid := parseUUID(query.Get("region_id"))
	category, capability := query.Get("category"), query.Get("capability")
	binding := "contacts/by-id/" + region.String() + "/" + category + "/" + capability
	limit, after, pageValid := s.readPage(query, binding)
	if !valid || !regionValid || !pageValid ||
		(category != "" && !ValidContactCategory(category)) ||
		(capability != "" && !ValidCapability(capability)) {
		writeProblem(c, http.StatusBadRequest, "VALIDATION_FAILED", 0)
		return
	}

	ctx := c.Request.Context()
	exists, err := s.queries.RegionExists(ctx, region)
	if err != nil {
		WriteUnavailable(c)
		return
	}
	if !exists {
		writeProblem(c, http.StatusNotFound, "NOT_FOUND", 0)
		return
	}
	rows, err := s.queries.ListPublishedContacts(ctx, sqlc.ListPublishedContactsParams{
		RegionID: region, Category: category, Capability: capability, AfterID: after, PageSize: int32(limit + 1),
	})
	if err != nil {
		WriteUnavailable(c)
		return
	}

	page := listPage[publicContact]{Items: make([]publicContact, 0, min(len(rows), limit))}
	for _, row := range rows[:min(len(rows), limit)] {
		page.Items = append(page.Items, publicContact{
			ID: row.ID, RegionID: row.RegionID, Category: row.Category, Capabilities: row.Capabilities,
			OrganizationName: row.OrganizationName, Name: row.Name, Phone: row.Phone, URL: row.Url,
			Hours: row.Hours, VerifiedAt: row.VerifiedAt, ExpiresAt: row.ExpiresAt, VerificationStatus: row.VerificationStatus,
		})
	}
	if len(rows) > limit {
		page.NextCursor = s.pageCursor(binding, rows[limit-1].ID)
	}
	c.JSON(http.StatusOK, page)
}

var uuidPattern = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)

func parseUUID(value string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	valid := uuidPattern.MatchString(value) && id.Scan(value) == nil && id.Valid
	return id, valid
}

func listQuery(c *gin.Context, fields ...string) (url.Values, bool) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, false
	}
	for key, values := range query {
		if !slices.Contains(fields, key) || len(values) != 1 || values[0] == "" {
			return nil, false
		}
	}
	return query, true
}

func (s *Service) readPage(query url.Values, binding string) (int, pgtype.UUID, bool) {
	var id pgtype.UUID
	limit := 30
	if value := query.Get("limit"); value != "" {
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 || number > 100 {
			return 0, id, false
		}
		limit = number
	}
	if value := query.Get("cursor"); value != "" {
		if len(value) != base64.RawURLEncoding.EncodedLen(16+sha256.Size) {
			return 0, id, false
		}
		raw, err := base64.RawURLEncoding.Strict().DecodeString(value)
		if err != nil || len(raw) != 16+sha256.Size || !hmac.Equal(raw[16:], s.cursorMAC(binding, raw[:16])) {
			return 0, id, false
		}
		copy(id.Bytes[:], raw[:16])
		id.Valid = true
	}
	return limit, id, true
}

func (s *Service) pageCursor(binding string, id pgtype.UUID) *string {
	raw := append(id.Bytes[:], s.cursorMAC(binding, id.Bytes[:])...)
	value := base64.RawURLEncoding.EncodeToString(raw)
	return &value
}

func (s *Service) cursorMAC(binding string, id []byte) []byte {
	mac := hmac.New(sha256.New, s.cursorKey[:])
	mac.Write([]byte("public-geo-cursor\x00" + binding + "\x00"))
	mac.Write(id)
	return mac.Sum(nil)
}
