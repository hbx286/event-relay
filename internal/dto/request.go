package dto

type IDRequest struct {
	ID int64 `uri:"id" binding:"required,gt=0"`
}

type CursorRequest[T any] struct {
	Cursor *T  `form:"cursor" binding:"omitempty"`
	Limit  int `form:"limit,default=20" binding:"min=1,max=100"`
}
