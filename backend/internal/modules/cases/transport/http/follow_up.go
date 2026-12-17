package transport

import (
	"io"
	"net/http"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/command"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

func parseObservation(raw []byte) (command.Observation, bool) {
	var cmd command.Observation
	var timestamp string
	if !decodeCreateObject(raw, map[string]createField{
		"observations": {target: &cmd.Observations},
		"observed_at":  {target: &timestamp},
		"private_note": {target: &cmd.PrivateNote, optional: true},
	}) || !normalizeObservations(cmd.Observations) || !validPrivateText(cmd.PrivateNote, 2000) {
		return command.Observation{}, false
	}
	if cmd.PrivateNote != nil {
		trimmed := strings.TrimSpace(*cmd.PrivateNote)
		if trimmed == "" {
			return command.Observation{}, false
		}
		cmd.PrivateNote = &trimmed
	}
	var valid bool
	cmd.ObservedAt, valid = parseObservationTime(timestamp)
	return cmd, valid && (len(cmd.Observations) > 0 || cmd.PrivateNote != nil)
}

func (s Participation) followCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	key, valid := readCaseKey(c)
	if !id.Valid || !valid || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	if _, err := s.Follow(c.Request.Context(), credentials(c), id, key, nil, false); err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s Participation) unfollowCase(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	if !id.Valid || !emptyCaseCommand(c.Request) {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	if _, err := s.Follow(c.Request.Context(), credentials(c), id, "", nil, true); err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s Participation) addObservation(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id := value.ParseID(c.Param("id"))
	raw, key, valid := readCaseCommand(c)
	if !id.Valid || !valid || c.Request.URL.RawQuery != "" {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	observation, valid := parseObservation(raw)
	if !valid {
		writeCaseProblem(c, contract.ErrInvalid)
		return
	}
	result, err := s.Follow(c.Request.Context(), credentials(c), id, key, &observation, false)
	if err != nil {
		writeCaseProblem(c, err)
		return
	}
	c.JSON(http.StatusCreated, witnessResponse(result))
}

func emptyCaseCommand(request *http.Request) bool {
	if request.URL.RawQuery != "" || request.ContentLength > 0 {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, 1))
	return err == nil && len(body) == 0
}
