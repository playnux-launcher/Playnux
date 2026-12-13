package system_test

import (
	"testing"

	"github.com/playnux/core/api/system"
	"github.com/playnux/core/app"
)

var _ system.API = (*app.App)(nil)

func TestAppImplementsSystemAPI(t *testing.T) {}
