package transport

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/identity/contract"
	httpapi "github.com/DmitryPostolenko/animal-sos/backend/internal/platform/http"
	"github.com/gin-gonic/gin"
)

func Request(c *gin.Context, mobile bool) (contract.Erasure, error) {
	device, ok := contract.OptionalDevice(c.Request.Header.Values("X-Device-ID"))
	if !ok || c.Request.URL.RawQuery != "" {
		return contract.Erasure{}, contract.ErrInvalid
	}
	return contract.Erasure{
		Credentials: contract.Bearer(c.Request.Header.Values("Authorization")),
		Mobile:      mobile, Device: device, IP: c.ClientIP(),
	}, nil
}

func Challenge(c *gin.Context, mobile bool, start contract.StartDeletion) (contract.EmailChallenge, error) {
	in, err := Request(c, mobile)
	if err != nil {
		return contract.EmailChallenge{}, err
	}
	if mobile {
		if c.Request.ContentLength != 0 || len(c.Request.TransferEncoding) != 0 {
			return contract.EmailChallenge{}, contract.ErrInvalid
		}
		return start(c.Request.Context(), in, "", "")
	}
	body, valid := httpapi.ReadStringObject(c, "email", "locale")
	if !valid {
		return contract.EmailChallenge{}, contract.ErrInvalid
	}
	return start(c.Request.Context(), in, body["email"], body["locale"])
}
