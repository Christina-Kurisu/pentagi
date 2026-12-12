package fileanalysis

import (
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/domain"
)

func normalize(request domain.Object, owner string) (domain.Object, []byte, error) {
	return functionanalysis.Normalize(request, owner)
}
