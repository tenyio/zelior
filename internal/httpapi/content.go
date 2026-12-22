package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"zelior/internal/auth"
	"zelior/internal/system"
)

func contentError(c *gin.Context, err error) bool {
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return false
	case errors.Is(err, system.ErrContentInput):
		writeError(c, 400, "VALIDATION_FAILED", "请检查名称、链接、层级或附件选项")
	case errors.Is(err, system.ErrContentVersion):
		writeError(c, 409, "VERSION_CONFLICT", "数据已更新或删除，请刷新后重试")
	case errors.Is(err, system.ErrBuiltinPolicy):
		writeError(c, 409, "BUILTIN_POLICY", "内置本地存储策略不能删除")
	case errors.Is(err, system.ErrDefaultInUse):
		writeError(c, 409, "UPLOAD_DEFAULT", "请先在附件设置中更换默认策略或分组")
	case errors.Is(err, system.ErrContentUsed):
		writeError(c, 409, "POLICY_IN_USE", "含有附件的策略不能删除或更换对象存储地址、存储桶或访问风格")
	case errors.Is(err, system.ErrContentMissing):
		writeError(c, 404, "NOT_FOUND", "附件不存在")
	case errors.Is(err, system.ErrPolicyLimit):
		writeError(c, 413, "POLICY_LIMIT", "头像不能超过 5 MB")
	case errors.Is(err, system.ErrPolicyMedia):
		writeError(c, 400, "POLICY_MEDIA", "请上传有效的 PNG、JPEG 或 GIF 头像，宽高均不得超过 4096 像素")
	case errors.Is(err, system.ErrPublicBase):
		writeError(c, 400, "PUBLIC_BASE", "请填写有效的 HTTP 或 HTTPS 公开地址，可包含桶名或路径，不能包含账号、查询参数或片段")
	case errors.Is(err, system.ErrAttachmentPath):
		writeError(c, 400, "ATTACHMENT_PATH", "附件路径过长或与系统路径冲突，请调整上传目录或文件名")
	case errors.Is(err, system.ErrUploadDirectory):
		writeError(c, 400, "UPLOAD_DIRECTORY", "请检查上传目录和占位符，目录仅支持英文、数字、下划线、短横线及 / 分隔的子目录")
	case errors.Is(err, system.ErrEndpoint):
		writeError(c, 400, "STORAGE_ENDPOINT", "请填写有效的 HTTP 或 HTTPS 服务地址，不含路径、账号、查询参数或片段")
	case errors.Is(err, system.ErrS3Connection):
		writeError(c, 400, "STORAGE_CONNECTION_REQUIRED", "请为 S3 存储策略配置连接地址、存储桶和访问密钥")
	case errors.Is(err, system.ErrPolicyCredentials):
		writeError(c, 400, "STORAGE_CREDENTIALS", "请同时填写 Access Key ID 和 Access Key Secret")
	case errors.Is(err, system.ErrPolicyRecovery):
		writeError(c, 409, "STORAGE_RECOVERY", "无法确认原存储桶或已有附件，未覆盖旧连接。请核对原地址、桶名、访问风格和对象读取权限")
	case errors.Is(err, system.ErrStorageKey):
		writeError(c, 503, "STORAGE_KEY", "存储凭据不可用，请联系管理员核对存储策略并重新填写连接凭据")
	case errors.Is(err, system.ErrDuplicateFile):
		writeError(c, 409, "DUPLICATE_FILE", "此策略下已存在同名附件")
	case errors.Is(err, system.ErrStorage):
		writeError(c, 503, "STORAGE_UNAVAILABLE", "存储暂不可用，请检查存储配置或连接")
	case errors.As(err, &pg) && pg.Code == "23505":
		writeError(c, 409, "DUPLICATE", "名称或存储位置已被使用")
	default:
		return userError(c, err)
	}
	return true
}

func contentID(c *gin.Context) (int64, bool) {
	if c.Param("id") == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		contentError(c, system.ErrContentInput)
		return 0, false
	}
	return id, true
}

type publicNavigation struct {
	Data      []system.MenuEntry `json:"data"`
	HomeTheme *system.HomeTheme  `json:"home_theme,omitempty"`
}

func registerContent(router *gin.Engine, s Services, origin string) {
	m := system.Content{DB: s.Users.DB, Storage: s.Storage}
	routes := router.Group("/api/v1")
	menu := func(op string) gin.HandlerFunc {
		return protectWrite(s.Auth, op, "SITE_MENU", func(c *gin.Context, a auth.Account, _ string) {
			id, ok := contentID(c)
			if !ok {
				return
			}
			var body system.MenuInput
			if !bindJSONLimit(c, origin, &body, 2<<20) {
				return
			}
			id, err := m.SaveMenu(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), op, id, body)
			if !contentError(c, err) {
				c.JSON(200, gin.H{"data": strconv.FormatInt(id, 10)})
			}
		})
	}
	folder := func(op, target string) gin.HandlerFunc {
		return protectWrite(s.Auth, op, target, func(c *gin.Context, a auth.Account, _ string) {
			id, ok := contentID(c)
			if !ok {
				return
			}
			var input system.FolderInput
			if !bindJSON(c, origin, &input) {
				return
			}
			if op == system.AttachmentPolicyManage && c.Request.Method == http.MethodPut && input.Connection != nil {
				// Recovery can spend the entire default 15s write window checking
				// objects. Leave time for the transaction, audit and HTTP response.
				_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(time.Minute))
			}
			id, err := m.Folder(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), op, id, input, c.Request.Method == "DELETE")
			if !contentError(c, err) {
				c.JSON(200, gin.H{"data": strconv.FormatInt(id, 10)})
			}
		})
	}
	files := func(op string) gin.HandlerFunc {
		return protectWrite(s.Auth, op, "ATTACHMENT", func(c *gin.Context, a auth.Account, _ string) {
			var input system.FileChange
			if !bindJSON(c, origin, &input) {
				return
			}
			if !contentError(c, m.ChangeFiles(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), op, input)) {
				c.Status(204)
			}
		})
	}
	// @Summary 查看菜单组
	// @Tags 站点菜单
	// @Security BearerAuth
	// @Produce json
	// @Success 200 {object} swaggerData{data=[]system.SiteMenu} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/site-menus [get]
	routes.GET("/site-menus", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		rows, err := m.SiteMenus(c.Request.Context(), a)
		if !contentError(c, err) {
			c.JSON(200, gin.H{"data": rows})
		}
	}))
	// @Summary 新建或克隆菜单
	// @Tags 站点菜单
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.MenuInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/site-menus [post]
	routes.POST("/site-menus", menu(system.SiteMenuCreate))
	// @Summary 修改菜单及其菜单项
	// @Tags 站点菜单
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.MenuInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/site-menus/{id} [put]
	routes.PUT("/site-menus/:id", menu(system.SiteMenuUpdate))
	// @Summary 设置为主菜单
	// @Tags 站点菜单
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.MenuInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/site-menus/{id}/primary [post]
	routes.POST("/site-menus/:id/primary", menu(system.SiteMenuPrimary))
	// @Summary 删除菜单
	// @Tags 站点菜单
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.MenuInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/site-menus/{id} [delete]
	routes.DELETE("/site-menus/:id", menu(system.SiteMenuDelete))
	// @Summary 读取主菜单和公开首页主题
	// @Tags 站点菜单
	// @Produce json
	// @Success 200 {object} publicNavigation "操作成功"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/public/navigation [get]
	routes.GET("/public/navigation", func(c *gin.Context) {
		items, err := m.Navigation(c.Request.Context())
		c.Header("Cache-Control", "no-cache")
		if !contentError(c, err) {
			c.JSON(200, publicNavigation{Data: items, HomeTheme: s.Settings.HomeTheme(c.Request.Context())})
		}
	})
	// @Summary 新建附件分组
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.FolderInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachment-groups [post]
	routes.POST("/attachment-groups", folder(system.AttachmentGroupManage, "ATTACHMENT_GROUP"))
	// @Summary 重命名附件分组
	// @Tags 附件库
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.FolderInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachment-groups/{id} [put]
	routes.PUT("/attachment-groups/:id", folder(system.AttachmentGroupManage, "ATTACHMENT_GROUP"))
	// @Summary 删除附件分组
	// @Tags 附件库
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.FolderInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachment-groups/{id} [delete]
	routes.DELETE("/attachment-groups/:id", folder(system.AttachmentGroupManage, "ATTACHMENT_GROUP"))
	// @Summary 新建存储策略
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.FolderInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/storage-policies [post]
	routes.POST("/storage-policies", folder(system.AttachmentPolicyManage, "STORAGE_POLICY"))
	// @Summary 验证对象存储桶连接
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.ProbeInput true "对象存储配置"
	// @Success 204 "可访问存储桶"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/storage-policies/verify [post]
	routes.POST("/storage-policies/verify", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		var in system.ProbeInput
		if !bindJSON(c, origin, &in) {
			return
		}
		if !contentError(c, m.Probe(c.Request.Context(), a, in)) {
			c.Status(204)
		}
	}))

	// @Summary 重命名存储策略
	// @Tags 附件库
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.FolderInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/storage-policies/{id} [put]
	routes.PUT("/storage-policies/:id", folder(system.AttachmentPolicyManage, "STORAGE_POLICY"))
	// @Summary 删除存储策略
	// @Description 内置本地存储策略不可删除。自建策略需先解除默认设置并清空关联附件。
	// @Tags 附件库
	// @Security BearerAuth
	// @Param id path integer true "资源 ID"
	// @Accept json
	// @Param body body system.FolderInput true "请求参数"
	// @Produce json
	// @Success 200 {object} swaggerData{data=string} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/storage-policies/{id} [delete]
	routes.DELETE("/storage-policies/:id", folder(system.AttachmentPolicyManage, "STORAGE_POLICY"))
	// @Summary 筛选附件
	// @Tags 附件库
	// @Security BearerAuth
	// @Param filter query system.FileFilter false "筛选条件"
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.Library} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachments [get]
	routes.GET("/attachments", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		var filters system.FileFilter
		if c.ShouldBindQuery(&filters) != nil {
			contentError(c, system.ErrContentInput)
			return
		}
		out, err := m.Library(c.Request.Context(), a, filters)
		if !contentError(c, err) {
			c.JSON(200, gin.H{"data": out})
		}
	}))
	// @Summary 获取可分享的附件地址，私有桶返回站内相对路径
	// @Tags 附件库
	// @Security BearerAuth
	// @Param id query []int true "附件 ID，最多 100 项" collectionFormat(multi)
	// @Produce json
	// @Success 200 {object} swaggerData{data=map[string]string} "按附件 ID 返回地址"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权"
	// @Failure 404 {object} apiErrorResponse "附件不存在"
	// @Router /api/v1/attachments/public-links [get]
	routes.GET("/attachments/public-links", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		var query struct {
			IDs []int64 `form:"id" binding:"required,min=1,max=100,dive,gt=0"`
		}
		if c.ShouldBindQuery(&query) != nil {
			contentError(c, system.ErrContentInput)
			return
		}
		links, err := m.AttachmentLinks(c.Request.Context(), a, query.IDs)
		if !contentError(c, err) {
			c.Header("Cache-Control", "no-store")
			c.JSON(200, gin.H{"data": links})
		}
	}))
	// @Summary 扫描 S3 年月目录，查询已登记和未登记的对象
	// @Tags 附件库
	// @Security BearerAuth
	// @Param filter query system.S3Filter false "月份 YYYY-MM，默认当月"
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.Library} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/s3-associations [get]
	routes.GET("/s3-associations", protect(s.Auth, func(c *gin.Context, a auth.Account, _ string) {
		var filters system.S3Filter
		if c.ShouldBindQuery(&filters) != nil {
			contentError(c, system.ErrContentInput)
			return
		}
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(time.Minute))
		out, err := m.S3Associations(c.Request.Context(), a, filters)
		if !contentError(c, err) {
			c.JSON(200, gin.H{"data": out})
		}
	}))
	// @Summary 取消 S3 关联，保留文件和公开链接
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.FileChange true "取消关联仅传 items，保留原分组"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或关联状态冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachments/detach [post]
	routes.POST("/attachments/detach", files(system.AttachmentDetach))
	// @Summary 登记桶内对象或恢复 S3 附件
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.S3Change true "已登记传 items，未登记传 month 和 objects，共 1 至 100 条。可选 group_id 仅用于未登记对象，默认未分组"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或关联状态冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/s3-associations/associate [post]
	routes.POST("/s3-associations/associate", protectWrite(s.Auth, system.S3Associate, "ATTACHMENT", func(c *gin.Context, a auth.Account, _ string) {
		var input system.S3Change
		if !bindJSONLimit(c, origin, &input, 256*1024) {
			return
		}
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(time.Minute))
		if !contentError(c, m.AssociateS3(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), input)) {
			c.Status(204)
		}
	}))
	// @Summary 移动或重命名附件
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.FileChange true "请求参数"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachments/move [post]
	routes.POST("/attachments/move", files(system.AttachmentUpdate))
	// @Summary 删除附件
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept json
	// @Param body body system.FileChange true "请求参数"
	// @Success 204 "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachments/delete [post]
	routes.POST("/attachments/delete", files(system.AttachmentDelete))
	upload := func(personal bool) gin.HandlerFunc {
		op := system.AttachmentUpload
		if personal {
			op = system.PersonalUpload
		}
		return protectWrite(s.Auth, op, "ATTACHMENT", func(c *gin.Context, a auth.Account, _ string) {
			if from := c.GetHeader("Origin"); from != "" && !sameOrigin(from, origin) {
				writeError(c, 403, "ORIGIN_DENIED", "请求来源不受信任")
				return
			}
			if c.ContentType() != "multipart/form-data" {
				writeError(c, 415, "UNSUPPORTED_MEDIA_TYPE", "请选择文件上传")
				return
			}
			var policy int64
			var group *int64
			var err error
			if personal {
				options, e := m.PersonalOptions(c.Request.Context(), a)
				if contentError(c, e) {
					return
				}
				if !(c.Query("purpose") == "avatar" && options.CanAvatar || (c.Query("purpose") == "personal" || c.Query("purpose") == "link-icon") && options.CanUpload) {
					contentError(c, auth.ErrForbidden)
					return
				}
			} else {
				if err := m.CheckUpload(c.Request.Context(), a); contentError(c, err) {
					return
				}
				policy, err = strconv.ParseInt(c.Query("policy_id"), 10, 64)
				if err != nil || policy < 1 {
					writeError(c, 400, "UPLOAD_POLICY", "请选择有效的存储策略")
					return
				}
				if raw := c.Query("group_id"); raw != "" {
					id, err := strconv.ParseInt(raw, 10, 64)
					if err != nil || id < 1 {
						writeError(c, 400, "UPLOAD_GROUP", "请选择有效的附件分组")
						return
					}
					group = &id
				}
			}
			control := http.NewResponseController(c.Writer)
			deadline := time.Now().Add(10 * time.Minute)
			_ = control.SetReadDeadline(deadline)
			_ = control.SetWriteDeadline(deadline)
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, system.MaxAttachmentSize+(1<<20))
			file, err := readUpload(c.Request, m.Storage.Dir)
			if err != nil {
				uploadReadError(c, err)
				return
			}
			defer file.close()
			var item system.Attachment
			if personal {
				item, err = m.UploadPersonal(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), file.name, c.Query("purpose"), file, file.size)
			} else {
				item, err = m.Upload(c.Request.Context(), a, c.Writer.Header().Get("X-Request-ID"), file.name, policy, group, file, file.size)
			}
			if !contentError(c, err) {
				c.JSON(200, gin.H{"data": item})
			}
		})
	}
	// @Summary 上传公开附件
	// @Tags 附件库
	// @Security BearerAuth
	// @Accept multipart/form-data
	// @Param file formData file true "公开附件"
	// @Param policy_id query integer true "存储策略"
	// @Param group_id query integer false "分组"
	// @Produce json
	// @Success 200 {object} swaggerData{data=system.Attachment} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "未授权或来源不受信任"
	// @Failure 409 {object} apiErrorResponse "版本或名称冲突"
	// @Failure 413 {object} apiErrorResponse "请求过大"
	// @Failure 415 {object} apiErrorResponse "不支持的内容类型"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/attachments [post]
	routes.POST("/attachments", upload(false))
	// @Summary 上传个人公开附件或头像
	// @Tags 系统设置
	// @Security BearerAuth
	// @Produce json
	// @Accept multipart/form-data
	// @Param file formData file true "公开附件"
	// @Param purpose query string true "上传用途" Enums(avatar,personal,link-icon)
	// @Success 200 {object} swaggerData{data=system.Attachment} "操作成功"
	// @Failure 400 {object} apiErrorResponse "参数无效"
	// @Failure 401 {object} apiErrorResponse "会话失效"
	// @Failure 403 {object} apiErrorResponse "权限不足"
	// @Failure 409 {object} apiErrorResponse "配置冲突"
	// @Failure 413 {object} apiErrorResponse "请求体过大"
	// @Failure 415 {object} apiErrorResponse "格式无效"
	// @Failure 429 {object} apiErrorResponse "请求频繁"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/me/attachments [post]
	routes.POST("/me/attachments", upload(true))
	// @Summary 公开访问附件
	// @Tags 附件库
	// @Param key path string true "文件标识"
	// @Success 200 {file} file "附件内容"
	// @Failure 503 {object} apiErrorResponse "服务不可用"
	// @Router /api/v1/public/files/{key} [get]
	routes.GET("/public/files/:key", func(c *gin.Context) { serveAttachment(c, m, c.Param("key"), false) })
	// @Summary 按公开地址访问附件
	// @Tags 附件库
	// @Param year path string true "年份"
	// @Param month path string true "月份"
	// @Param filename path string true "公开文件名"
	// @Success 200 {file} file "附件内容"
	// @Failure 404 {object} apiErrorResponse "附件不存在"
	// @Router /files/{year}/{month}/{filename} [get]
	router.GET("/files/:year/:month/:filename", func(c *gin.Context) { serveAttachment(c, m, system.PublicAttachmentPath(c.Request.URL.Path), false) })

}

func serveAttachment(c *gin.Context, m system.Content, key string, fallback bool) bool {
	item, file, err := m.PublicFile(c.Request.Context(), key)
	if errors.Is(err, system.ErrContentMissing) && fallback {
		return false
	}
	if contentError(c, err) {
		return true
	}
	defer file.Close()
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	mode := "attachment"
	media := item.MediaType
	if strings.HasPrefix(media, "image/") || strings.HasPrefix(media, "video/") || strings.HasPrefix(media, "audio/") {
		mode = "inline"
	} else {
		media = "application/octet-stream"
	}
	c.Header("Content-Type", media)
	c.Header("Content-Disposition", mime.FormatMediaType(mode, map[string]string{"filename": item.Name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("Cache-Control", "no-cache")
	http.ServeContent(c.Writer, c.Request, item.Name, item.CreatedAt, file)
	return true
}
