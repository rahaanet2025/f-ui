package cronjob

import (
	"github.com/alireza0/s-ui/logger"
	"github.com/alireza0/s-ui/service"
)

// FuiIranJob keeps the Iran rule-sets the core routes with no older than a
// day. It only downloads while some Iran rule is in use.
type FuiIranJob struct{}

func NewFuiIranJob() *FuiIranJob {
	return &FuiIranJob{}
}

func (j *FuiIranJob) Run() {
	if err := service.FuiIranRefresh(false); err != nil {
		logger.Warning("Iran rules: ", err)
	}
}
