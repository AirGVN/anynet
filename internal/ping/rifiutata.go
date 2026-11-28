package ping

import (
	"errors"
	"syscall"
)

func isRifiutata(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, errWSAECONNREFUSED)
}
