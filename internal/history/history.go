package history

import (
	"fmt"
	"slices"
	"time"
)

const (
	Forever    Retention = "forever"
	NinetyDays Retention = "90_days"
	ThirtyDays Retention = "30_days"
	SevenDays  Retention = "7_days"

	Unrated  Rating = ""
	Liked    Rating = "liked"
	Disliked Rating = "disliked"
)

type (
	Retention string
	Rating    string

	// Entry holds the names of its profile, provider and model as plain text, because it outlives all three.
	Entry struct {
		ID             int64
		CreatedAt      time.Time
		Operation      string
		SourceLanguage string
		TargetLanguage string
		Tone           string
		Profile        string
		Provider       string
		Model          string
		Source         string
		Result         string
		Rating         Rating
	}
)

func (r Rating) validate() error {
	if !slices.Contains([]Rating{Unrated, Liked, Disliked}, r) {
		return fmt.Errorf("rating %q: %w", r, ErrUnknownRating)
	}
	return nil
}

func (r Retention) Validate() error {
	_, err := r.days()
	return err
}

func (r Retention) days() (int, error) {
	switch r {
	case Forever, "":
		return 0, nil
	case NinetyDays:
		return 90, nil
	case ThirtyDays:
		return 30, nil
	case SevenDays:
		return 7, nil
	default:
		return 0, fmt.Errorf("retention %q: %w", r, ErrUnknownRetention)
	}
}
