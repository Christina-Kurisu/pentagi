package fileanalysis

import "urca/internal/providers/rea"

type REA = rea.REA

func NewREA(config Config) (*REA, error) {
	if e := config.Validate(); e != nil {
		return nil, e
	}
	return rea.New(config.native(), config.Context.Artifact)
}
