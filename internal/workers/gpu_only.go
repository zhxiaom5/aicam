package workers

import (
	"fmt"

	"github.com/zhxiaom5/aicam/internal/sidecar"
)

type statusClient interface {
	Status() (*sidecar.StatusResult, error)
}

func errGPUOnly(msg string) error {
	return fmt.Errorf("GPU-only mode: %s", msg)
}

func ValidateGPUOnly(client statusClient) error {
	if client == nil {
		return errGPUOnly("sidecar not configured")
	}
	st, err := client.Status()
	if err != nil {
		return errGPUOnly(err.Error())
	}
	if !st.Ready || !st.GPU {
		msg := st.Error
		if msg == "" {
			if st.Mode != "" {
				msg = fmt.Sprintf("sidecar unavailable (mode=%s)", st.Mode)
			} else {
				msg = "sidecar unavailable"
			}
		}
		return errGPUOnly(msg)
	}
	return nil
}
