package errs

const (
	CodeSuccess int = 0

	// 业务实体不存在
	CodeEntityNotFound int = 10001
	// 业务实体已存在
	CodeEntityExisted int = 10002
	// 业务实体状态不允许当前操作
	CodeInvalidEntityState int = 10003

	// 请求参数错误
	CodeRequestParamError int = 40000

	// 鉴权
	CodeUnauthorized int = 40100
	CodeForbidden    int = 40300

	// 请求体过大
	CodeRequestBodyTooLarge int = 41300
)
