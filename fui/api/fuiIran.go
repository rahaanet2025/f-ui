package api

import (
	"github.com/alireza0/s-ui/service"

	"github.com/gin-gonic/gin"
)

// FuiIranStatus reports the Iran rules' settings and lists for the Rules page.
func (a *ApiService) FuiIranStatus(c *gin.Context) {
	status, err := service.GetFuiIranStatus()
	jsonObj(c, status, err)
}

// FuiIranUpdate downloads the Iran lists now.
func (a *ApiService) FuiIranUpdate(c *gin.Context) {
	err := service.FuiIranRefresh(true)
	if err != nil {
		jsonMsg(c, "fuiIranUpdate", err)
		return
	}
	status, err := service.GetFuiIranStatus()
	jsonObj(c, status, err)
}
