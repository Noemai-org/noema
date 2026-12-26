package rowreader

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/explanation"
)

var _ explanation.SubjectRef = (*Source)(nil)

// SubjectOf is not built yet.
func (s *Source) SubjectOf(context.Context, explanation.Subject, string) (string, error) {
	return "", errors.New("rowreader: not built")
}
