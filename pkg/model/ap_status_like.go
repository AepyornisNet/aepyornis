package model

type APStatusLike struct {
	Model

	StatusID   uint64    `json:"status_id"`
	Status     *APStatus `json:"-"`
	ProfileID  *uint64   `json:"profile_id,omitempty"`
	Profile    *Profile  `json:"-"`
	ActivityID string    `json:"activity_id,omitempty"`
}

func (APStatusLike) TableName() string {
	return "ap_status_likes"
}
